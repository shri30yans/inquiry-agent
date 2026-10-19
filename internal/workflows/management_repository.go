package workflows

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

var (
	// ErrNotFound means the automation or draft does not exist in the workspace.
	ErrNotFound = errors.New("workflows: automation not found")
	// ErrArchived marks an automation that cannot be changed after archival.
	ErrArchived = errors.New("workflows: archived automation cannot be edited")
	// ErrChannelUnavailable marks a trigger channel that is not connected.
	ErrChannelUnavailable = errors.New("workflows: trigger channel is not active")
	// ErrMemberUnavailable marks an action assigned to an inactive workspace member.
	ErrMemberUnavailable = errors.New("workflows: action member is not active")
	// ErrStatusConflict means the requested status transition is not allowed.
	ErrStatusConflict = errors.New("workflows: invalid status transition")
	// ErrNameConflict marks a duplicate automation name in the workspace.
	ErrNameConflict = errors.New("workflows: automation name already exists")
)

// Summary is the latest saved definition and status of one automation.
type Summary struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	Description string     `json:"description"`
	Status      string     `json:"status"`
	VersionID   string     `json:"version_id"`
	Version     int        `json:"version"`
	Definition  Definition `json:"definition"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

// RunSummary is the operator view of one execution attempt.
type RunSummary struct {
	ID              string          `json:"id"`
	VersionID       string          `json:"version_id"`
	Mode            string          `json:"mode"`
	Status          string          `json:"status"`
	SourceMessageID *string         `json:"source_message_id"`
	ConversationID  *string         `json:"conversation_id"`
	Definition      json.RawMessage `json:"definition"`
	Input           json.RawMessage `json:"input"`
	Trace           json.RawMessage `json:"trace"`
	Error           *string         `json:"error"`
	StartedAt       time.Time       `json:"started_at"`
	FinishedAt      *time.Time      `json:"finished_at"`
	RetryOfRunID    *string         `json:"retry_of_run_id"`
	RetriedBy       string          `json:"retried_by"`
	CanRetry        bool            `json:"can_retry"`
}

// ManagementTransactions keeps automation and version changes atomic.
type ManagementTransactions interface {
	Tx(ctx context.Context, fn func(ctx context.Context, tx db.Querier) error) error
}

// PostgresManagementRepository persists editable automation definitions and run views.
type PostgresManagementRepository struct {
	q  db.Querier
	tx ManagementTransactions
}

// NewPostgresManagementRepository constructs the PostgreSQL implementation.
func NewPostgresManagementRepository(q db.Querier, tx ManagementTransactions) (*PostgresManagementRepository, error) {
	if q == nil || tx == nil {
		return nil, errors.New("workflows: management repository needs a querier and transaction runner")
	}
	return &PostgresManagementRepository{q: q, tx: tx}, nil
}

// List returns a bounded page and indicates whether another page exists.
func (r *PostgresManagementRepository) List(ctx context.Context, org string, limit, offset int) ([]Summary, bool, error) {
	rows, err := r.q.Query(ctx, `SELECT w.id::text,w.name,w.description,w.status,COALESCE(v.id::text,''),COALESCE(v.version,0),COALESCE(v.definition,'{}'::jsonb),w.updated_at FROM workflows w LEFT JOIN LATERAL (SELECT id,version,definition FROM workflow_versions WHERE workflow_id=w.id ORDER BY version DESC LIMIT 1) v ON true WHERE w.org_id=$1::uuid AND w.status<>'archived' ORDER BY w.updated_at DESC,w.id LIMIT $2 OFFSET $3`, org, limit+1, offset)
	if err != nil {
		return nil, false, fmt.Errorf("workflows: list: %w", err)
	}
	defer rows.Close()
	items := make([]Summary, 0)
	for rows.Next() {
		var item Summary
		var definition []byte
		if err := rows.Scan(&item.ID, &item.Name, &item.Description, &item.Status, &item.VersionID, &item.Version, &definition, &item.UpdatedAt); err != nil {
			return nil, false, fmt.Errorf("workflows: scan summary: %w", err)
		}
		if err := json.Unmarshal(definition, &item.Definition); err != nil {
			return nil, false, fmt.Errorf("workflows: decode definition: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, false, fmt.Errorf("workflows: read summaries: %w", err)
	}
	hasMore := len(items) > limit
	if hasMore {
		items = items[:limit]
	}
	return items, hasMore, nil
}

// Create stores an automation and its first draft version atomically.
func (r *PostgresManagementRepository) Create(ctx context.Context, org, actor, name, description string, definition []byte, checksum string) (string, error) {
	var id string
	err := r.tx.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		if err := tx.QueryRow(ctx, `INSERT INTO workflows(org_id,name,description,created_by) VALUES($1::uuid,$2,$3,NULLIF($4,'')::uuid) RETURNING id::text`, org, name, description, actor).Scan(&id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO workflow_versions(org_id,workflow_id,version,definition,checksum,created_by) VALUES($1::uuid,$2::uuid,1,$3::jsonb,$4,NULLIF($5,'')::uuid)`, org, id, string(definition), checksum, actor); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return "", mapManagementError("create", err)
	}
	return id, nil
}

// Update replaces the current draft or creates a new version atomically.
func (r *PostgresManagementRepository) Update(ctx context.Context, org, id, actor, name, description string, definition []byte, checksum string) error {
	err := r.tx.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		var status string
		if err := tx.QueryRow(ctx, `SELECT status FROM workflows WHERE id=$1::uuid AND org_id=$2::uuid FOR UPDATE`, id, org).Scan(&status); err != nil {
			if db.IsNotFound(err) {
				return ErrNotFound
			}
			return err
		}
		if status == "archived" {
			return ErrArchived
		}
		if _, err := tx.Exec(ctx, `UPDATE workflows SET name=$3,description=$4 WHERE id=$1::uuid AND org_id=$2::uuid`, id, org, name, description); err != nil {
			return err
		}
		var versionID string
		err := tx.QueryRow(ctx, `SELECT id::text FROM workflow_versions WHERE workflow_id=$1::uuid AND status='draft' ORDER BY version DESC LIMIT 1 FOR UPDATE`, id).Scan(&versionID)
		if err == nil {
			_, err = tx.Exec(ctx, `UPDATE workflow_versions SET definition=$2::jsonb,checksum=$3 WHERE id=$1::uuid`, versionID, string(definition), checksum)
			return err
		}
		if !errors.Is(err, db.ErrNoRows) {
			return err
		}
		var next int
		if err := tx.QueryRow(ctx, `SELECT COALESCE(max(version),0)+1 FROM workflow_versions WHERE workflow_id=$1::uuid`, id).Scan(&next); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO workflow_versions(org_id,workflow_id,version,definition,checksum,created_by) VALUES($1::uuid,$2::uuid,$3,$4::jsonb,$5,NULLIF($6,'')::uuid)`, org, id, next, string(definition), checksum, actor)
		return err
	})
	return mapManagementError("update", err)
}

// Publish validates the draft's channel and member dependencies, then swaps versions atomically.
func (r *PostgresManagementRepository) Publish(ctx context.Context, org, id, actor string) error {
	err := r.tx.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		var status string
		if err := tx.QueryRow(ctx, `SELECT status FROM workflows WHERE id=$1::uuid AND org_id=$2::uuid FOR UPDATE`, id, org).Scan(&status); err != nil {
			if db.IsNotFound(err) {
				return ErrNotFound
			}
			return err
		}
		if status == "archived" {
			return ErrArchived
		}
		var versionID string
		var raw []byte
		if err := tx.QueryRow(ctx, `SELECT id::text,definition FROM workflow_versions WHERE workflow_id=$1::uuid AND org_id=$2::uuid AND status='draft' ORDER BY version DESC LIMIT 1 FOR UPDATE`, id, org).Scan(&versionID, &raw); err != nil {
			if db.IsNotFound(err) {
				return ErrNotFound
			}
			return err
		}
		var definition Definition
		if err := json.Unmarshal(raw, &definition); err != nil {
			return fmt.Errorf("workflows: decode draft for publish: %w", err)
		}
		normalized, _, _, err := Checksum(definition)
		if err != nil {
			return fmt.Errorf("workflows: validate draft for publish: %w", err)
		}
		for _, channel := range normalized.Trigger.Channels {
			var connected bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM channel_accounts WHERE org_id=$1::uuid AND channel=$2 AND status='active')`, org, channel).Scan(&connected); err != nil {
				return err
			}
			if !connected {
				return ErrChannelUnavailable
			}
		}
		actions := append(append([]Action(nil), normalized.Actions...), normalized.ElseActions...)
		checkedMembers := make(map[string]bool)
		for _, action := range actions {
			if action.UserID == "" || checkedMembers[action.UserID] {
				continue
			}
			var active bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM organization_memberships m JOIN users u ON u.id=m.user_id WHERE m.org_id=$1::uuid AND m.user_id=$2::uuid AND m.status='active' AND u.status='active')`, org, action.UserID).Scan(&active); err != nil {
				return err
			}
			if !active {
				return ErrMemberUnavailable
			}
			checkedMembers[action.UserID] = true
		}
		if _, err := tx.Exec(ctx, `UPDATE workflow_versions SET status='retired' WHERE workflow_id=$1::uuid AND status='published'`, id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE workflow_versions SET status='published',published_by=NULLIF($2,'')::uuid,published_at=now() WHERE id=$1::uuid`, versionID, actor); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE workflows SET status='active',current_version_id=$2::uuid,active_since=now() WHERE id=$1::uuid AND org_id=$3::uuid`, id, versionID, org)
		return err
	})
	return mapManagementError("publish", err)
}

// SetStatus allows only active-to-paused and paused-to-active transitions.
func (r *PostgresManagementRepository) SetStatus(ctx context.Context, org, id, status string) error {
	result, err := r.q.Exec(ctx, `UPDATE workflows SET status=$3,active_since=CASE WHEN $3='active' THEN now() ELSE active_since END WHERE id=$1::uuid AND org_id=$2::uuid AND ((status='active' AND $3='paused') OR (status='paused' AND $3='active'))`, id, org, status)
	if err != nil {
		return fmt.Errorf("workflows: set status: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrStatusConflict
	}
	return nil
}

// Draft returns the latest draft definition when one exists.
func (r *PostgresManagementRepository) Draft(ctx context.Context, org, id string) (Definition, bool, error) {
	var raw []byte
	err := r.q.QueryRow(ctx, `SELECT definition FROM workflow_versions WHERE workflow_id=$1::uuid AND org_id=$2::uuid AND status='draft' ORDER BY version DESC LIMIT 1`, id, org).Scan(&raw)
	if errors.Is(err, db.ErrNoRows) {
		return Definition{}, false, nil
	}
	if err != nil {
		return Definition{}, false, fmt.Errorf("workflows: read draft: %w", err)
	}
	var definition Definition
	if err := json.Unmarshal(raw, &definition); err != nil {
		return Definition{}, false, fmt.Errorf("workflows: decode draft: %w", err)
	}
	return definition, true, nil
}

// Runs returns the most recent execution attempts and their retry eligibility.
func (r *PostgresManagementRepository) Runs(ctx context.Context, org, id string) ([]RunSummary, error) {
	rows, err := r.q.Query(ctx, `SELECT r.id::text,r.workflow_version_id::text,r.mode,r.status,r.source_message_id::text,r.conversation_id::text,r.definition_snapshot,r.input_snapshot,r.trace,r.error_detail,r.started_at,r.finished_at,r.retry_of_run_id::text,COALESCE(NULLIF(u.display_name,''),u.email::text,''),
		(r.mode IN ('live','retry') AND (r.status='failed' OR (r.status='running' AND r.started_at<=now()-interval '5 minutes')) AND c.status NOT IN ('resolved','archived') AND r.source_message_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM workflow_runs retry WHERE retry.retry_of_run_id=r.id))
		FROM workflow_runs r LEFT JOIN users u ON u.id=r.retried_by_user_id LEFT JOIN conversations c ON c.id=r.conversation_id AND c.org_id=r.org_id WHERE r.org_id=$1::uuid AND r.workflow_id=$2::uuid ORDER BY r.started_at DESC LIMIT 100`, org, id)
	if err != nil {
		return nil, fmt.Errorf("workflows: list runs: %w", err)
	}
	defer rows.Close()
	runs := make([]RunSummary, 0)
	for rows.Next() {
		var run RunSummary
		if err := rows.Scan(&run.ID, &run.VersionID, &run.Mode, &run.Status, &run.SourceMessageID, &run.ConversationID, &run.Definition, &run.Input, &run.Trace, &run.Error, &run.StartedAt, &run.FinishedAt, &run.RetryOfRunID, &run.RetriedBy, &run.CanRetry); err != nil {
			return nil, fmt.Errorf("workflows: scan run: %w", err)
		}
		runs = append(runs, run)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("workflows: read runs: %w", err)
	}
	return runs, nil
}

func mapManagementError(operation string, err error) error {
	if err == nil || errors.Is(err, ErrNotFound) || errors.Is(err, ErrArchived) || errors.Is(err, ErrChannelUnavailable) || errors.Is(err, ErrMemberUnavailable) {
		return err
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "workflows_name_org_key" {
		return ErrNameConflict
	}
	return fmt.Errorf("workflows: %s: %w", operation, err)
}

// Get loads a rule independently of list pagination, always within its tenant.
func (r *PostgresManagementRepository) Get(ctx context.Context, org, id string) (Summary, error) {
	var item Summary
	var definition []byte
	err := r.q.QueryRow(ctx, `SELECT w.id::text,w.name,w.description,w.status,v.id::text,v.version,v.definition,w.updated_at
 FROM workflows w JOIN LATERAL(SELECT id,version,definition FROM workflow_versions WHERE workflow_id=w.id AND org_id=w.org_id ORDER BY version DESC LIMIT 1) v ON true
 WHERE w.org_id=$1::uuid AND w.id=$2::uuid AND w.status<>'archived'`, org, id).Scan(&item.ID, &item.Name, &item.Description, &item.Status, &item.VersionID, &item.Version, &definition, &item.UpdatedAt)
	if db.IsNotFound(err) {
		return Summary{}, ErrNotFound
	}
	if err != nil {
		return Summary{}, err
	}
	if err := json.Unmarshal(definition, &item.Definition); err != nil {
		return Summary{}, err
	}
	return item, nil
}
