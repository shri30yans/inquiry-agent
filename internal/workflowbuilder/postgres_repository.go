package workflowbuilder

import (
	"context"
	"errors"
	"fmt"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

type PostgresRepository struct{ q db.Querier }

func NewPostgresRepository(q db.Querier) (*PostgresRepository, error) {
	if q == nil {
		return nil, errors.New("workflowbuilder: database querier is required")
	}
	return &PostgresRepository{q: q}, nil
}

func (r *PostgresRepository) ConnectedChannels(ctx context.Context, org string) (map[string]bool, error) {
	rows, err := r.q.Query(ctx, `SELECT DISTINCT channel FROM channel_accounts WHERE org_id=$1::uuid AND status='active'`, org)
	if err != nil {
		return nil, fmt.Errorf("workflowbuilder: query connected channels: %w", err)
	}
	defer rows.Close()
	connected := make(map[string]bool)
	for rows.Next() {
		var channel string
		if err := rows.Scan(&channel); err != nil {
			return nil, fmt.Errorf("workflowbuilder: scan connected channel: %w", err)
		}
		connected[channel] = true
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("workflowbuilder: read connected channels: %w", err)
	}
	return connected, nil
}

func (r *PostgresRepository) ActiveMembers(ctx context.Context, org string, limit int) ([]Member, error) {
	rows, err := r.q.Query(ctx, `SELECT u.id::text,COALESCE(NULLIF(u.display_name,''),'Workspace member '||row_number() OVER (ORDER BY u.id)::text) FROM organization_memberships m JOIN users u ON u.id=m.user_id WHERE m.org_id=$1::uuid AND m.status='active' AND u.status='active' ORDER BY lower(COALESCE(NULLIF(u.display_name,''),u.email::text)),u.id LIMIT $2`, org, limit)
	if err != nil {
		return nil, fmt.Errorf("workflowbuilder: query active workspace members: %w", err)
	}
	defer rows.Close()
	members := make([]Member, 0)
	for rows.Next() {
		var member Member
		if err := rows.Scan(&member.ID, &member.Name); err != nil {
			return nil, fmt.Errorf("workflowbuilder: scan active member: %w", err)
		}
		members = append(members, member)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("workflowbuilder: read active workspace members: %w", err)
	}
	return members, nil
}
