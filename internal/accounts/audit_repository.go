package accounts

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

// action it describes survives is not evidence.
func (r *Repository) AppendAudit(ctx context.Context, q db.Querier, event AuditEvent) (AuditEvent, error) {
	// Defaults come first: "no outcome stated" means success, which is exactly what
	// the column default in audit_events says. Validating before that would reject
	// the empty value the schema is prepared to accept.
	if event.ID == "" {
		event.ID = ids.New()
	}
	if event.Outcome == "" {
		event.Outcome = AuditSucceeded
	}
	if err := event.Validate(); err != nil {
		return AuditEvent{}, err
	}

	metadata := "{}"
	if event.Metadata != (AuditMetadata{}) {
		raw, err := json.Marshal(event.Metadata)
		if err != nil {
			return AuditEvent{}, fmt.Errorf("identity: append audit metadata: %w", err)
		}
		metadata = string(raw)
	}

	out, err := scanAudit(q.QueryRow(ctx, `
		INSERT INTO audit_events (
			id, org_id, actor_type, actor_id, action, target_type, target_id,
			outcome, reason, correlation_id, request_id, metadata
		)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, $7::uuid, $8, $9, $10, $11, $12::jsonb)
		RETURNING `+auditColumns,
		event.ID, event.OrgID, string(event.ActorType), nullable(event.ActorID),
		event.Action, event.TargetType, event.TargetID, string(event.Outcome),
		nullable(event.Reason), nullable(event.CorrelationID), nullable(event.RequestID), metadata))
	if err != nil {
		return AuditEvent{}, failure("append audit", err)
	}
	return out, nil
}

// AuditFilter narrows an audit read. Every field is optional; an empty filter
// still returns only the named tenant's rows.
type AuditFilter struct {
	Actions    []string
	ActorTypes []ActorType
	TargetType string
	TargetID   string
	From       *time.Time
	To         *time.Time
	// Limit bounds the page. Zero means DefaultAuditLimit, and a large limit is
	// clamped: audit is append-heavy and unbounded reads of it are a memory
	// incident waiting for a busy tenant.
	Limit int
}

// DefaultAuditLimit is the page size when a caller does not ask for one.
const DefaultAuditLimit = 100

// maxAuditLimit caps any single read.
const maxAuditLimit = 1000

// ListAudit reads a tenant's history, newest first.
//
// The filter is assembled from a fixed list of predicates with numbered
// placeholders, so no caller-supplied text ever reaches the SQL string.
func (r *Repository) ListAudit(ctx context.Context, q db.Querier, orgID string, filter AuditFilter) ([]AuditEvent, error) {
	limit := filter.Limit
	if limit <= 0 {
		limit = DefaultAuditLimit
	}
	if limit > maxAuditLimit {
		limit = maxAuditLimit
	}

	var (
		clause = []string{"org_id = $1::uuid"}
		args   = []any{orgID}
	)
	next := func() string {
		n := len(args) + 1
		return fmt.Sprintf("$%d", n)
	}
	if len(filter.Actions) > 0 {
		clause = append(clause, "action = ANY("+next()+")")
		args = append(args, toStrings(filter.Actions))
	}
	if len(filter.ActorTypes) > 0 {
		clause = append(clause, "actor_type = ANY("+next()+")")
		args = append(args, toStrings(filter.ActorTypes))
	}
	if filter.TargetType != "" {
		clause = append(clause, "target_type = "+next())
		args = append(args, filter.TargetType)
	}
	if filter.TargetID != "" {
		clause = append(clause, "target_id = "+next()+"::uuid")
		args = append(args, filter.TargetID)
	}
	if filter.From != nil {
		clause = append(clause, "created_at >= "+next())
		args = append(args, *filter.From)
	}
	if filter.To != nil {
		clause = append(clause, "created_at <= "+next())
		args = append(args, *filter.To)
	}
	args = append(args, limit)

	rows, err := q.Query(ctx, `
		SELECT `+auditColumns+`
		FROM audit_events
		WHERE `+strings.Join(clause, " AND ")+`
		ORDER BY created_at DESC, id DESC
		LIMIT $`+fmt.Sprint(len(args)), args...)
	if err != nil {
		return nil, failure("list audit", err)
	}
	defer rows.Close()

	var out []AuditEvent
	for rows.Next() {
		e, err := scanAudit(rows)
		if err != nil {
			return nil, failure("list audit", err)
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, failure("list audit", err)
	}
	return out, nil
}

// toStrings flattens a typed string slice for an = ANY(...) comparison, keeping
// the Go vocabulary types while the SQL stays parameterised.
func toStrings[T ~string](in []T) []string {
	out := make([]string, len(in))
	for i, v := range in {
		out[i] = string(v)
	}
	return out
}

// Row scanners. The column order in each must match the corresponding *Columns
// constant; a mismatch is a type error at Scan time, which is loud enough to
// catch in a test rather than silently mislabelled data.

func scanAudit(row rowScanner) (AuditEvent, error) {
	var (
		e        AuditEvent
		actor    string
		outcome  string
		raw      []byte
		metadata AuditMetadata
	)
	if err := row.Scan(&e.ID, &e.OrgID, &actor, &e.ActorID, &e.Action, &e.TargetType,
		&e.TargetID, &outcome, &e.Reason, &e.CorrelationID, &e.RequestID, &raw, &e.CreatedAt); err != nil {
		return AuditEvent{}, err
	}
	e.ActorType = ActorType(actor)
	e.Outcome = AuditOutcome(outcome)
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &metadata); err != nil {
			return AuditEvent{}, fmt.Errorf("identity: audit metadata: %w", err)
		}
		e.Metadata = metadata
	}
	return e, nil
}
