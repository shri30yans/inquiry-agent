package conversations

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

func (r *PostgresInboxRepository) Update(ctx context.Context, org, id string, input UpdateInput) (UpdateResult, error) {
	if input.AssigneeUserID != nil && *input.AssigneeUserID != "" {
		if ids.Validate(*input.AssigneeUserID) != nil {
			return UpdateResult{}, errors.New("conversations: invalid assignee ID")
		}
		var active bool
		if err := r.q.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM organization_memberships m JOIN users u ON u.id=m.user_id WHERE m.org_id=$1::uuid AND m.user_id=$2::uuid AND m.status='active' AND u.status='active')`, org, *input.AssigneeUserID).Scan(&active); err != nil {
			return UpdateResult{}, fmt.Errorf("conversations: verify assignee: %w", err)
		}
		if !active {
			return UpdateResult{}, ErrInactiveAssignee
		}
	}
	var result UpdateResult
	err := r.tx.Tx(ctx, func(txCtx context.Context, tx db.Querier) error {
		var previousID *string
		var previousPriority string
		if err := tx.QueryRow(txCtx, `SELECT assignee_user_id::text,priority FROM conversations WHERE id=$1::uuid AND org_id=$2::uuid FOR UPDATE`, id, org).Scan(&previousID, &previousPriority); err != nil {
			return err
		}
		if err := tx.QueryRow(txCtx, `UPDATE conversations SET status=COALESCE($3,status),priority=COALESCE($8,priority),assignee_user_id=CASE WHEN $4 THEN NULLIF($5,'')::uuid ELSE assignee_user_id END,human_takeover=CASE WHEN $6 THEN $7 WHEN COALESCE($3,status)='needs_attention' THEN true WHEN $4 THEN NULLIF($5,'') IS NOT NULL ELSE human_takeover END,resolved_at=CASE WHEN COALESCE($3,status)='resolved' THEN COALESCE(resolved_at,now()) ELSE NULL END WHERE id=$1::uuid AND org_id=$2::uuid RETURNING status,assignee_user_id::text`, id, org, input.Status, input.AssigneeUserID != nil, value(input.AssigneeUserID), input.HumanTakeover != nil, input.HumanTakeover, input.Priority).Scan(&result.Status, &result.AssigneeUserID); err != nil {
			return err
		}
		previous, assigned := value(previousID), value(result.AssigneeUserID)
		if previous != assigned {
			if _, err := tx.Exec(txCtx, `INSERT INTO conversation_assignment_events(org_id,conversation_id,previous_user_id,assigned_user_id,actor_user_id,source) VALUES($1::uuid,$2::uuid,NULLIF($3,'')::uuid,NULLIF($4,'')::uuid,$5::uuid,'manual')`, org, id, previous, assigned, input.ActorID); err != nil {
				return err
			}
		}
		if input.Priority != nil && previousPriority != *input.Priority {
			if _, err := tx.Exec(txCtx, `INSERT INTO conversation_activity_events(org_id,conversation_id,actor_user_id,kind,details) VALUES($1::uuid,$2::uuid,$3::uuid,'priority_changed',jsonb_build_object('from',$4::text,'to',$5::text))`, org, id, input.ActorID, previousPriority, *input.Priority); err != nil {
				return err
			}
		}
		if input.Status != nil && *input.Status == "resolved" {
			if _, err := tx.Exec(txCtx, `INSERT INTO conversation_activity_events(org_id,conversation_id,actor_user_id,kind) VALUES($1::uuid,$2::uuid,$3::uuid,'resolved')`, org, id, input.ActorID); err != nil {
				return err
			}
		}
		return nil
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return UpdateResult{}, ErrInboxNotFound
	}
	if err != nil {
		return UpdateResult{}, fmt.Errorf("conversations: update conversation: %w", err)
	}
	return result, nil
}

func value(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
