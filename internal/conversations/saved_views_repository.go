// Package savedviews owns persistence for saved inbox, pipeline and contact views.
package conversations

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
	// ErrDuplicateName marks a duplicate name in the same workspace and scope.
	ErrDuplicateName = errors.New("saved views: name already exists in this scope")
	// ErrNotFound marks a missing view or one the caller cannot delete.
	ErrNotFound = errors.New("saved views: not found or not manageable")
)

// View is one saved filter configuration.
type View struct {
	ID          string          `json:"id"`
	Scope       string          `json:"scope"`
	Name        string          `json:"name"`
	Visibility  string          `json:"visibility"`
	OwnerUserID *string         `json:"owner_user_id"`
	CreatedBy   *string         `json:"created_by"`
	Filters     json.RawMessage `json:"filters"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
}

// PostgresRepository persists saved views in PostgreSQL.
type PostgresRepository struct{ q db.Querier }

// NewPostgresRepository constructs the PostgreSQL implementation.
func NewPostgresRepository(q db.Querier) (*PostgresRepository, error) {
	if q == nil {
		return nil, errors.New("saved views: postgres repository needs a querier")
	}
	return &PostgresRepository{q: q}, nil
}

// List returns shared views and the requesting user's personal views.
func (r *PostgresRepository) List(ctx context.Context, org, scope, user string) ([]View, error) {
	rows, err := r.q.Query(ctx, `SELECT id::text,scope,name,visibility,owner_user_id::text,created_by::text,filters,created_at,updated_at FROM saved_views WHERE org_id=$1::uuid AND scope=$2 AND (visibility='shared' OR owner_user_id=$3::uuid) ORDER BY visibility,name`, org, scope, user)
	if err != nil {
		return nil, fmt.Errorf("saved views: list: %w", err)
	}
	defer rows.Close()
	items := make([]View, 0)
	for rows.Next() {
		var item View
		var filters []byte
		if err := rows.Scan(&item.ID, &item.Scope, &item.Name, &item.Visibility, &item.OwnerUserID, &item.CreatedBy, &filters, &item.CreatedAt, &item.UpdatedAt); err != nil {
			return nil, fmt.Errorf("saved views: scan: %w", err)
		}
		item.Filters = append(json.RawMessage(nil), filters...)
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("saved views: read: %w", err)
	}
	return items, nil
}

// Create stores a view and returns its identifier.
func (r *PostgresRepository) Create(ctx context.Context, org, scope, name, visibility, user string, filters json.RawMessage) (string, error) {
	var id string
	err := r.q.QueryRow(ctx, `INSERT INTO saved_views(org_id,scope,name,visibility,owner_user_id,created_by,filters) VALUES($1::uuid,$2,$3,$4,CASE WHEN $4='personal' THEN NULLIF($5,'')::uuid ELSE NULL END,NULLIF($5,'')::uuid,$6::jsonb) RETURNING id::text`, org, scope, name, visibility, user, string(filters)).Scan(&id)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return "", ErrDuplicateName
		}
		return "", fmt.Errorf("saved views: create: %w", err)
	}
	return id, nil
}

// Delete removes an owned view or a shared view for an administrator.
func (r *PostgresRepository) Delete(ctx context.Context, org, id, user string, isAdmin bool) error {
	result, err := r.q.Exec(ctx, `DELETE FROM saved_views WHERE id=$1::uuid AND org_id=$2::uuid AND (created_by=$3::uuid OR (visibility='shared' AND $4))`, id, org, user, isAdmin)
	if err != nil {
		return fmt.Errorf("saved views: delete: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
