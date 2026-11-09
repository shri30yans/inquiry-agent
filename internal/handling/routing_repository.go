package handling

import (
	"context"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

type RoutingScope struct {
	OrganizationID string
	ConversationID string
}

type LiveInboundInput struct {
	MessageID      string
	OrganizationID string
}

type TakeoverInput struct {
	Scope      RoutingScope
	AssigneeID string
}

type AssignmentEventInput struct {
	OrganizationID string
	ConversationID string
	PreviousUserID string
	AssignedUserID string
}

type RoutingEscalationInput struct {
	OrganizationID string
	ConversationID string
	MessageID      string
	RuleID         string
	Reason         string
	SLAMinutes     int
}

type RoutingRepository struct{}

func (RoutingRepository) IsLiveInbound(ctx context.Context, q db.Querier, in LiveInboundInput) (bool, error) {
	var live bool
	err := q.QueryRow(ctx, `SELECT public.is_live_inbound($1::uuid,$2::uuid)`, in.MessageID, in.OrganizationID).Scan(&live)
	return live, err
}

func (RoutingRepository) ListApplicableRules(ctx context.Context, q db.Querier, scope RoutingScope) ([]escalationRule, error) {
	rows, err := q.Query(ctx, `SELECT r.id::text,r.name,r.match_text,CASE WHEN m.user_id IS NULL THEN '' ELSE r.assigned_user_id::text END,r.sla_minutes FROM escalation_rules r JOIN policy_escalation_rules selected ON selected.rule_id=r.id AND selected.org_id=r.org_id JOIN channel_policy_assignments assignment ON assignment.handling_policy_id=selected.policy_id AND assignment.org_id=selected.org_id AND assignment.is_default JOIN conversations scoped ON scoped.account_id=assignment.channel_account_id AND scoped.org_id=assignment.org_id AND scoped.id=$2::uuid LEFT JOIN organization_memberships m ON m.org_id=r.org_id AND m.user_id=r.assigned_user_id AND m.status='active' LEFT JOIN users u ON u.id=m.user_id AND u.status='active' WHERE r.org_id=$1::uuid AND r.enabled AND (r.assigned_user_id IS NULL OR u.id IS NOT NULL) ORDER BY r.priority DESC,r.created_at,r.id`, scope.OrganizationID, scope.ConversationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	rules := make([]escalationRule, 0)
	for rows.Next() {
		var rule escalationRule
		if err := rows.Scan(&rule.ID, &rule.Name, &rule.MatchText, &rule.AssigneeID, &rule.SLAMinutes); err != nil {
			return nil, err
		}
		rules = append(rules, rule)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return rules, nil
}

func (RoutingRepository) LockAssignee(ctx context.Context, q db.Querier, scope RoutingScope) (*string, error) {
	var id *string
	err := q.QueryRow(ctx, `SELECT assignee_user_id::text FROM conversations WHERE id=$1::uuid AND org_id=$2::uuid FOR UPDATE`, scope.ConversationID, scope.OrganizationID).Scan(&id)
	return id, err
}

func (RoutingRepository) TakeOver(ctx context.Context, q db.Querier, in TakeoverInput) (*string, error) {
	var id *string
	err := q.QueryRow(ctx, `UPDATE conversations SET status='needs_attention',human_takeover=true,assignee_user_id=COALESCE(NULLIF($3,'')::uuid,assignee_user_id),resolved_at=NULL WHERE id=$1::uuid AND org_id=$2::uuid RETURNING assignee_user_id::text`, in.Scope.ConversationID, in.Scope.OrganizationID, in.AssigneeID).Scan(&id)
	return id, err
}

func (RoutingRepository) RecordAssignment(ctx context.Context, q db.Querier, in AssignmentEventInput) error {
	_, err := q.Exec(ctx, `INSERT INTO conversation_assignment_events(org_id,conversation_id,previous_user_id,assigned_user_id,source) VALUES($1::uuid,$2::uuid,NULLIF($3,'')::uuid,NULLIF($4,'')::uuid,'escalation')`, in.OrganizationID, in.ConversationID, in.PreviousUserID, in.AssignedUserID)
	return err
}

func (RoutingRepository) InsertEscalation(ctx context.Context, q db.Querier, in RoutingEscalationInput) error {
	_, err := q.Exec(ctx, `INSERT INTO conversation_escalations(org_id,conversation_id,source_message_id,rule_id,reason,sla_due_at) VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,$5,CASE WHEN $6 > 0 THEN now()+($6 * interval '1 minute') ELSE NULL END) ON CONFLICT(source_message_id) WHERE rule_id IS NOT NULL DO NOTHING`, in.OrganizationID, in.ConversationID, in.MessageID, in.RuleID, in.Reason, in.SLAMinutes)
	return err
}
