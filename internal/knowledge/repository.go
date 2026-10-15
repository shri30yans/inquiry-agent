// Package knowledge owns persistence for versioned workspace knowledge.
package knowledge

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
	// ErrNotFound means the requested item is not in the workspace or is inactive.
	ErrNotFound = errors.New("knowledge: not found")
	// ErrDraftOnly means only draft items can be edited or published.
	ErrDraftOnly = errors.New("knowledge: only drafts can be edited or published")
	// ErrExpired means the item must have its expiry corrected before publishing.
	ErrExpired = errors.New("knowledge: expired item cannot be published")
	// ErrDuplicateVersion means a concurrent request already created or published this version.
	ErrDuplicateVersion = errors.New("knowledge: version already exists")
)

// Item is one version of a workspace knowledge entry.
type Item struct {
	ID           string     `json:"id"`
	SeriesID     string     `json:"series_id"`
	Version      int        `json:"version"`
	SupersedesID *string    `json:"supersedes_id"`
	Kind         string     `json:"kind"`
	Title        string     `json:"title"`
	Body         string     `json:"body"`
	SourceLabel  string     `json:"source_label"`
	SourceURL    string     `json:"source_url"`
	Tags         []string   `json:"tags"`
	Status       string     `json:"status"`
	ApprovedBy   *string    `json:"approved_by"`
	ApprovedAt   *time.Time `json:"approved_at"`
	ExpiresAt    *time.Time `json:"expires_at"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

// Input contains the editable knowledge fields.
type Input struct {
	SupersedesID string
	Kind         string
	Title        string
	Body         string
	SourceLabel  string
	SourceURL    string
	Tags         []string
	ExpiresAt    *time.Time
}

// TransactionRunner keeps an item's state changes and audit events atomic.
type TransactionRunner interface {
	Tx(ctx context.Context, fn func(context.Context, db.Querier) error) error
}

// PostgresRepository persists knowledge items and audit events in PostgreSQL.
type PostgresRepository struct {
	q  db.Querier
	tx TransactionRunner
}

// NewPostgresRepository constructs a PostgreSQL-backed knowledge repository.
func NewPostgresRepository(q db.Querier, tx TransactionRunner) (*PostgresRepository, error) {
	if q == nil || tx == nil {
		return nil, errors.New("knowledge: postgres repository needs a querier and transaction runner")
	}
	return &PostgresRepository{q: q, tx: tx}, nil
}

const selectItem = `SELECT id::text,series_id::text,version,supersedes_id::text,kind,title,body,source_label,source_url,tags,status,approved_by::text,approved_at,expires_at,created_at,updated_at FROM knowledge_items`

// List returns all knowledge versions in stable workspace order.
func (r *PostgresRepository) List(ctx context.Context, org string) ([]Item, error) {
	rows, err := r.q.Query(ctx, selectItem+` WHERE org_id=$1::uuid ORDER BY CASE status WHEN 'draft' THEN 0 WHEN 'published' THEN 1 ELSE 2 END,updated_at DESC,series_id,version DESC`, org)
	if err != nil {
		return nil, fmt.Errorf("knowledge: list: %w", err)
	}
	defer rows.Close()
	items := make([]Item, 0)
	for rows.Next() {
		item, err := scanItem(rows)
		if err != nil {
			return nil, fmt.Errorf("knowledge: scan item: %w", err)
		}
		if item.Tags == nil {
			item.Tags = []string{}
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("knowledge: read items: %w", err)
	}
	return items, nil
}

// Create inserts a draft and its creation event in one transaction.
func (r *PostgresRepository) Create(ctx context.Context, org, actor string, in Input) (string, error) {
	var itemID string
	err := r.tx.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		seriesID, version := "", 1
		if in.SupersedesID != "" {
			if err := tx.QueryRow(ctx, `SELECT series_id::text,version+1 FROM knowledge_items WHERE id=$1::uuid AND org_id=$2::uuid FOR UPDATE`, in.SupersedesID, org).Scan(&seriesID, &version); err != nil {
				if db.IsNotFound(err) {
					return ErrNotFound
				}
				return fmt.Errorf("knowledge: find parent version: %w", err)
			}
		}
		if err := tx.QueryRow(ctx, `INSERT INTO knowledge_items(org_id,series_id,version,supersedes_id,kind,title,body,source_label,source_url,tags,expires_at,created_by) VALUES($1::uuid,COALESCE(NULLIF($2,'')::uuid,gen_random_uuid()),$3,NULLIF($4,'')::uuid,$5,$6,$7,$8,$9,$10,$11,NULLIF($12,'')::uuid) RETURNING id::text`, org, seriesID, version, in.SupersedesID, in.Kind, in.Title, in.Body, in.SourceLabel, in.SourceURL, in.Tags, in.ExpiresAt, actor).Scan(&itemID); err != nil {
			return err
		}
		details, err := json.Marshal(struct {
			Version int `json:"version"`
		}{Version: version})
		if err != nil {
			return fmt.Errorf("knowledge: encode creation event: %w", err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO knowledge_events(org_id,item_id,actor_user_id,kind,details) VALUES($1::uuid,$2::uuid,NULLIF($3,'')::uuid,'created',$4::jsonb)`, org, itemID, actor, details); err != nil {
			return fmt.Errorf("knowledge: record creation: %w", err)
		}
		return nil
	})
	if err != nil {
		return "", mapWriteError("create", err)
	}
	return itemID, nil
}

// Update changes a draft and writes its audit event atomically.
func (r *PostgresRepository) Update(ctx context.Context, org, id, actor string, in Input) error {
	err := r.tx.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		var status string
		if err := tx.QueryRow(ctx, `SELECT status FROM knowledge_items WHERE id=$1::uuid AND org_id=$2::uuid FOR UPDATE`, id, org).Scan(&status); err != nil {
			if db.IsNotFound(err) {
				return ErrNotFound
			}
			return fmt.Errorf("knowledge: lock item for update: %w", err)
		}
		if status != "draft" {
			return ErrDraftOnly
		}
		if _, err := tx.Exec(ctx, `UPDATE knowledge_items SET kind=$3,title=$4,body=$5,source_label=$6,source_url=$7,tags=$8,expires_at=$9 WHERE id=$1::uuid AND org_id=$2::uuid`, id, org, in.Kind, in.Title, in.Body, in.SourceLabel, in.SourceURL, in.Tags, in.ExpiresAt); err != nil {
			return fmt.Errorf("knowledge: update item: %w", err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO knowledge_events(org_id,item_id,actor_user_id,kind,details) VALUES($1::uuid,$2::uuid,NULLIF($3,'')::uuid,'edited','{}'::jsonb)`, org, id, actor); err != nil {
			return fmt.Errorf("knowledge: record edit: %w", err)
		}
		return nil
	})
	return mapWriteError("update", err)
}

// Publish archives the current version and publishes the selected draft atomically.
func (r *PostgresRepository) Publish(ctx context.Context, org, id, actor string) error {
	err := r.tx.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		var seriesID, status string
		var expired bool
		if err := tx.QueryRow(ctx, `SELECT series_id::text,status,(expires_at IS NOT NULL AND expires_at<=now()) FROM knowledge_items WHERE id=$1::uuid AND org_id=$2::uuid FOR UPDATE`, id, org).Scan(&seriesID, &status, &expired); err != nil {
			if db.IsNotFound(err) {
				return ErrNotFound
			}
			return fmt.Errorf("knowledge: lock item for publish: %w", err)
		}
		if status != "draft" {
			return ErrDraftOnly
		}
		if expired {
			return ErrExpired
		}
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, seriesID); err != nil {
			return fmt.Errorf("knowledge: lock version series: %w", err)
		}
		rows, err := tx.Query(ctx, `UPDATE knowledge_items SET status='archived' WHERE org_id=$1::uuid AND series_id=$2::uuid AND status='published' AND id<>$3::uuid RETURNING id::text`, org, seriesID, id)
		if err != nil {
			return fmt.Errorf("knowledge: archive previous version: %w", err)
		}
		previousIDs := make([]string, 0)
		for rows.Next() {
			var previousID string
			if err := rows.Scan(&previousID); err != nil {
				rows.Close()
				return fmt.Errorf("knowledge: read previous versions: %w", err)
			}
			previousIDs = append(previousIDs, previousID)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return fmt.Errorf("knowledge: read previous versions: %w", err)
		}
		rows.Close()
		for _, previousID := range previousIDs {
			if _, err := tx.Exec(ctx, `INSERT INTO knowledge_events(org_id,item_id,actor_user_id,kind,details) VALUES($1::uuid,$2::uuid,NULLIF($3,'')::uuid,'superseded',jsonb_build_object('by',$4::text))`, org, previousID, actor, id); err != nil {
				return fmt.Errorf("knowledge: record superseded version: %w", err)
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE knowledge_items SET status='published',approved_by=$3::uuid,approved_at=now() WHERE id=$1::uuid AND org_id=$2::uuid`, id, org, actor); err != nil {
			return fmt.Errorf("knowledge: publish item: %w", err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO knowledge_events(org_id,item_id,actor_user_id,kind,details) VALUES($1::uuid,$2::uuid,$3::uuid,'published',jsonb_build_object('version',(SELECT version FROM knowledge_items WHERE id=$2::uuid)))`, org, id, actor); err != nil {
			return fmt.Errorf("knowledge: record publication: %w", err)
		}
		return nil
	})
	return mapWriteError("publish", err)
}

// Archive marks a draft or published item archived and records the event atomically.
func (r *PostgresRepository) Archive(ctx context.Context, org, id, actor string) error {
	err := r.tx.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		result, err := tx.Exec(ctx, `UPDATE knowledge_items SET status='archived' WHERE id=$1::uuid AND org_id=$2::uuid AND status IN ('draft','published')`, id, org)
		if err != nil {
			return fmt.Errorf("knowledge: archive item: %w", err)
		}
		if result.RowsAffected() == 0 {
			return ErrNotFound
		}
		if _, err := tx.Exec(ctx, `INSERT INTO knowledge_events(org_id,item_id,actor_user_id,kind,details) VALUES($1::uuid,$2::uuid,NULLIF($3,'')::uuid,'archived','{}'::jsonb)`, org, id, actor); err != nil {
			return fmt.Errorf("knowledge: record archive: %w", err)
		}
		return nil
	})
	return mapWriteError("archive", err)
}

// Get returns one tenant-scoped item.
func (r *PostgresRepository) Get(ctx context.Context, org, id string) (Item, error) {
	item, err := scanItem(r.q.QueryRow(ctx, selectItem+` WHERE org_id=$1::uuid AND id=$2::uuid`, org, id))
	if err != nil {
		if db.IsNotFound(err) {
			return Item{}, ErrNotFound
		}
		return Item{}, fmt.Errorf("knowledge: get item: %w", err)
	}
	return item, nil
}

type scanner interface{ Scan(dest ...any) error }

func scanItem(row scanner) (Item, error) {
	var item Item
	err := row.Scan(&item.ID, &item.SeriesID, &item.Version, &item.SupersedesID, &item.Kind, &item.Title, &item.Body, &item.SourceLabel, &item.SourceURL, &item.Tags, &item.Status, &item.ApprovedBy, &item.ApprovedAt, &item.ExpiresAt, &item.CreatedAt, &item.UpdatedAt)
	return item, err
}

func mapWriteError(operation string, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, ErrNotFound) || errors.Is(err, ErrDraftOnly) || errors.Is(err, ErrExpired) {
		return err
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.ConstraintName {
		case "knowledge_version_key", "knowledge_one_child_version_idx":
			return ErrDuplicateVersion
		case "knowledge_one_published_version_idx":
			return ErrDuplicateVersion
		}
	}
	return fmt.Errorf("knowledge: %s: %w", operation, err)
}
