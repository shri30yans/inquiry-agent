package leads

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

// TransactionRunner keeps lead changes and their audit events atomic.
type TransactionRunner interface {
	Tx(ctx context.Context, fn func(txCtx context.Context, tx db.Querier) error) error
}

type OutboundEvents interface {
	Record(context.Context, db.Querier, string, string, any) (string, error)
}

// PostgresRepository persists leads and their append-only event history.
type PostgresRepository struct {
	q      db.Querier
	tx     TransactionRunner
	events OutboundEvents
}

// NewPostgresRepository constructs the PostgreSQL-backed lead repository.
func NewPostgresRepository(q db.Querier, tx TransactionRunner, events OutboundEvents) (*PostgresRepository, error) {
	if q == nil || tx == nil || events == nil {
		return nil, errors.New("leads: postgres repository needs a querier, transaction runner and outbound events")
	}
	return &PostgresRepository{q: q, tx: tx, events: events}, nil
}

const leadSelect = `SELECT l.id::text,l.title,l.contact_name,l.contact_email::text,l.company,l.value_minor,l.currency,l.stage,l.owner_user_id::text,COALESCE(NULLIF(u.display_name,''),u.email::text,''),l.conversation_id::text,COALESCE(c.subject,''),l.next_step,l.follow_up_at,l.loss_reason,l.created_at,l.updated_at FROM leads l LEFT JOIN users u ON u.id=l.owner_user_id LEFT JOIN conversations c ON c.id=l.conversation_id AND c.org_id=l.org_id`

// List returns one tenant-scoped page of leads.
func (r *PostgresRepository) List(ctx context.Context, org string, filters Filters, limit, offset int) (ListResult, error) {
	rows, err := r.q.Query(ctx, leadSelect+` WHERE l.org_id=$1::uuid AND ($2='' OR l.stage=$2) AND ($3='' OR ($3='unassigned' AND l.owner_user_id IS NULL) OR l.owner_user_id=CASE WHEN $3 IN ('','unassigned') THEN NULL ELSE $3::uuid END) AND ($4='' OR l.currency=$4) AND ($5='' OR l.title ILIKE '%'||$5||'%' OR l.contact_name ILIKE '%'||$5||'%' OR l.contact_email ILIKE '%'||$5||'%' OR l.company ILIKE '%'||$5||'%') ORDER BY CASE WHEN l.stage IN ('won','lost') THEN 1 ELSE 0 END,l.follow_up_at NULLS LAST,l.updated_at DESC,l.id LIMIT $6 OFFSET $7`, org, filters.Stage, filters.Owner, filters.Currency, filters.Query, limit+1, offset)
	if err != nil {
		return ListResult{}, fmt.Errorf("leads: list: %w", err)
	}
	defer rows.Close()
	items := make([]Lead, 0, limit+1)
	for rows.Next() {
		var item Lead
		if err := scanLead(rows, &item); err != nil {
			return ListResult{}, fmt.Errorf("leads: scan list item: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return ListResult{}, fmt.Errorf("leads: read list: %w", err)
	}
	hasMore := len(items) > limit
	if hasMore {
		items = items[:limit]
	}
	return ListResult{Items: items, HasMore: hasMore}, nil
}

// Create writes a lead and its creation event atomically.
func (r *PostgresRepository) Create(ctx context.Context, org, actor string, in CreateInput) (string, error) {
	var leadID string
	err := r.tx.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		if err := lockOwner(ctx, tx, org, in.OwnerUserID); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO leads(org_id,title,contact_name,contact_email,company,value_minor,currency,owner_user_id,conversation_id,stage,next_step,follow_up_at,loss_reason,closed_at,created_by) VALUES($1::uuid,$2,$3,$4,$5,$6,$7,NULLIF($8,'')::uuid,NULLIF($9,'')::uuid,$10,$11,$12,$13,CASE WHEN $10 IN ('won','lost') THEN now() ELSE NULL END,NULLIF($14,'')::uuid) RETURNING id::text`, org, in.Title, in.ContactName, in.ContactEmail, in.Company, in.ValueMinor, in.Currency, in.OwnerUserID, in.ConversationID, in.Stage, in.NextStep, in.FollowUpAt, in.LossReason, actor).Scan(&leadID); err != nil {
			return mapDatabaseError(err)
		}
		details, err := json.Marshal(struct {
			Stage string `json:"stage"`
		}{Stage: in.Stage})
		if err != nil {
			return fmt.Errorf("leads: encode create event: %w", err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO lead_events(org_id,lead_id,actor_user_id,kind,details) VALUES($1::uuid,$2::uuid,NULLIF($3,'')::uuid,'created',$4::jsonb)`, org, leadID, actor, string(details)); err != nil {
			return fmt.Errorf("leads: record creation event: %w", err)
		}
		if in.Stage == "qualified" {
			if _, err := r.events.Record(ctx, tx, org, "lead_qualified", qualifiedEvent{LeadID: leadID}); err != nil {
				return fmt.Errorf("leads: record qualified outbound event: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	return leadID, nil
}

// Update writes lead changes and the matching event atomically.
func (r *PostgresRepository) Update(ctx context.Context, org, id, actor string, in UpdateInput) error {
	return r.tx.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		var oldStage, oldOwner, oldLossReason string
		var oldUpdatedAt time.Time
		if err := tx.QueryRow(ctx, `SELECT stage,COALESCE(owner_user_id::text,''),loss_reason,updated_at FROM leads WHERE id=$1::uuid AND org_id=$2::uuid FOR UPDATE`, id, org).Scan(&oldStage, &oldOwner, &oldLossReason, &oldUpdatedAt); err != nil {
			if db.IsNotFound(err) {
				return ErrNotFound
			}
			return fmt.Errorf("leads: lock for update: %w", err)
		}
		if in.ExpectedUpdatedAt != nil && !in.ExpectedUpdatedAt.Equal(oldUpdatedAt) {
			return ErrChangedElsewhere
		}
		if in.OwnerUserID != nil {
			if err := lockOwner(ctx, tx, org, *in.OwnerUserID); err != nil {
				return err
			}
		}
		newStage := oldStage
		if in.Stage != nil {
			newStage = *in.Stage
		}
		lossReason := oldLossReason
		if in.LossReason != nil {
			lossReason = *in.LossReason
		}
		if newStage == "lost" && strings.TrimSpace(lossReason) == "" {
			return ErrLossReasonRequired
		}
		if _, err := tx.Exec(ctx, `UPDATE leads SET title=COALESCE($3,title),contact_name=COALESCE($4,contact_name),contact_email=COALESCE($5,contact_email),company=COALESCE($6,company),value_minor=CASE WHEN $16 THEN NULL ELSE COALESCE($7,value_minor) END,currency=COALESCE($8,currency),stage=$9,owner_user_id=CASE WHEN $10 THEN NULLIF($11,'')::uuid ELSE owner_user_id END,next_step=COALESCE($12,next_step),follow_up_at=CASE WHEN $17 THEN NULL ELSE COALESCE($13,follow_up_at) END,loss_reason=CASE WHEN $14 THEN $15 ELSE loss_reason END,closed_at=CASE WHEN $9 IN ('won','lost') THEN COALESCE(closed_at,now()) ELSE NULL END WHERE id=$1::uuid AND org_id=$2::uuid`, id, org, in.Title, in.ContactName, in.ContactEmail, in.Company, in.ValueMinor, in.Currency, newStage, in.OwnerUserID != nil, deref(in.OwnerUserID), in.NextStep, in.FollowUpAt, in.LossReason != nil, lossReason, in.ClearValue, in.ClearFollowUp); err != nil {
			return fmt.Errorf("leads: update: %w", err)
		}

		details := EventDetails{}
		fromStage, toStage := "", ""
		eventKind := ""
		if newStage != oldStage {
			fromStage, toStage = oldStage, newStage
			details.FromStage, details.ToStage = oldStage, newStage
			eventKind = "stage_changed"
		}
		newOwner := oldOwner
		if in.OwnerUserID != nil {
			newOwner = *in.OwnerUserID
		}
		if newOwner != oldOwner {
			details.FromOwner, details.ToOwner = oldOwner, newOwner
			if eventKind == "" {
				eventKind = "owner_changed"
			}
		}
		changedFields := make([]string, 0, 11)
		if in.Title != nil {
			changedFields = append(changedFields, "title")
		}
		if in.ContactName != nil {
			changedFields = append(changedFields, "contact_name")
		}
		if in.ContactEmail != nil {
			changedFields = append(changedFields, "contact_email")
		}
		if in.Company != nil {
			changedFields = append(changedFields, "company")
		}
		if in.ValueMinor != nil || in.ClearValue {
			changedFields = append(changedFields, "value")
		}
		if in.Currency != nil {
			changedFields = append(changedFields, "currency")
		}
		if in.NextStep != nil {
			changedFields = append(changedFields, "next_step")
		}
		if in.FollowUpAt != nil || in.ClearFollowUp {
			changedFields = append(changedFields, "follow_up_at")
		}
		if in.LossReason != nil {
			changedFields = append(changedFields, "loss_reason")
		}
		if len(changedFields) > 0 {
			details.ChangedFields = changedFields
		}
		if eventKind == "" {
			eventKind = "details_changed"
		}
		body, err := json.Marshal(details)
		if err != nil {
			return fmt.Errorf("leads: encode update event: %w", err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO lead_events(org_id,lead_id,actor_user_id,kind,from_stage,to_stage,details) VALUES($1::uuid,$2::uuid,NULLIF($3,'')::uuid,$4,NULLIF($5,'')::text,NULLIF($6,'')::text,$7::jsonb)`, org, id, actor, eventKind, fromStage, toStage, string(body)); err != nil {
			return fmt.Errorf("leads: record update event: %w", err)
		}
		if oldStage != "qualified" && newStage == "qualified" {
			if _, err := r.events.Record(ctx, tx, org, "lead_qualified", qualifiedEvent{LeadID: id}); err != nil {
				return fmt.Errorf("leads: record qualified outbound event: %w", err)
			}
		}
		return nil
	})
}

type qualifiedEvent struct {
	LeadID string `json:"lead_id"`
}

// Get reads one lead scoped to its workspace.
func (r *PostgresRepository) Get(ctx context.Context, org, id string) (Lead, error) {
	var item Lead
	if err := scanLead(r.q.QueryRow(ctx, leadSelect+` WHERE l.org_id=$1::uuid AND l.id=$2::uuid`, org, id), &item); err != nil {
		if db.IsNotFound(err) {
			return Lead{}, ErrNotFound
		}
		return Lead{}, fmt.Errorf("leads: get: %w", err)
	}
	return item, nil
}

// EventDetails records the fields that changed in a lead event.
type EventDetails struct {
	FromStage     string   `json:"from_stage,omitempty"`
	ToStage       string   `json:"to_stage,omitempty"`
	FromOwner     string   `json:"from_owner,omitempty"`
	ToOwner       string   `json:"to_owner,omitempty"`
	ChangedFields []string `json:"changed_fields,omitempty"`
}

func lockOwner(ctx context.Context, tx db.Querier, org, userID string) error {
	if userID == "" {
		return nil
	}
	var lockedID string
	err := tx.QueryRow(ctx, `SELECT m.user_id::text FROM organization_memberships m JOIN users u ON u.id=m.user_id WHERE m.org_id=$1::uuid AND m.user_id=$2::uuid AND m.status='active' AND u.status='active' FOR UPDATE OF m,u`, org, userID).Scan(&lockedID)
	if db.IsNotFound(err) {
		return ErrOwnerUnavailable
	}
	if err != nil {
		return fmt.Errorf("leads: lock owner: %w", err)
	}
	return nil
}

func scanLead(row interface{ Scan(dest ...any) error }, item *Lead) error {
	return row.Scan(&item.ID, &item.Title, &item.ContactName, &item.ContactEmail, &item.Company, &item.ValueMinor, &item.Currency, &item.Stage, &item.OwnerUserID, &item.OwnerName, &item.ConversationID, &item.ConversationSubject, &item.NextStep, &item.FollowUpAt, &item.LossReason, &item.CreatedAt, &item.UpdatedAt)
}

func mapDatabaseError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch {
		case pgErr.Code == "23505" && pgErr.ConstraintName == "leads_conversation_active_key":
			return ErrConversationAlreadyLinked
		case pgErr.Code == "23503" && pgErr.ConstraintName == "leads_conversation_org_fkey":
			return ErrConversationUnavailable
		}
	}
	return fmt.Errorf("leads: persist: %w", err)
}

func deref(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
