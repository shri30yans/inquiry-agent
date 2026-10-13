package inbox

import (
	"context"
	"strings"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

type escalationRule struct {
	ID         string
	Name       string
	MatchText  string
	AssigneeID string
	SLAMinutes int
}

func applyEscalationRules(ctx context.Context, tx db.Querier, orgID, conversationID, messageID, searchableText string) error {
	if strings.TrimSpace(searchableText) == "" {
		return nil
	}
	rows, err := tx.Query(ctx, `SELECT r.id::text,r.name,r.match_text,CASE WHEN m.user_id IS NULL THEN '' ELSE r.assigned_user_id::text END,r.sla_minutes FROM escalation_rules r LEFT JOIN organization_memberships m ON m.org_id=r.org_id AND m.user_id=r.assigned_user_id AND m.status='active' LEFT JOIN users u ON u.id=m.user_id AND u.status='active' WHERE r.org_id=$1::uuid AND r.enabled AND (r.assigned_user_id IS NULL OR u.id IS NOT NULL) ORDER BY r.priority DESC,r.created_at,r.id`, orgID)
	if err != nil {
		return err
	}
	rules := make([]escalationRule, 0)
	for rows.Next() {
		var rule escalationRule
		if err = rows.Scan(&rule.ID, &rule.Name, &rule.MatchText, &rule.AssigneeID, &rule.SLAMinutes); err != nil {
			rows.Close()
			return err
		}
		rules = append(rules, rule)
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	content := strings.ToLower(searchableText)
	var matched *escalationRule
	for i := range rules {
		if strings.Contains(content, strings.ToLower(rules[i].MatchText)) {
			matched = &rules[i]
			break
		}
	}
	if matched == nil {
		return nil
	}
	var previousID *string
	if err = tx.QueryRow(ctx, `SELECT assignee_user_id::text FROM conversations WHERE id=$1::uuid AND org_id=$2::uuid FOR UPDATE`, conversationID, orgID).Scan(&previousID); err != nil {
		return err
	}
	var assignedID *string
	if err = tx.QueryRow(ctx, `UPDATE conversations SET status='needs_attention',human_takeover=true,assignee_user_id=COALESCE(NULLIF($3,'')::uuid,assignee_user_id),resolved_at=NULL WHERE id=$1::uuid AND org_id=$2::uuid RETURNING assignee_user_id::text`, conversationID, orgID, matched.AssigneeID).Scan(&assignedID); err != nil {
		return err
	}
	previousValue, assignedValue := "", ""
	if previousID != nil {
		previousValue = *previousID
	}
	if assignedID != nil {
		assignedValue = *assignedID
	}
	if previousValue != assignedValue {
		if _, err = tx.Exec(ctx, `INSERT INTO conversation_assignment_events(org_id,conversation_id,previous_user_id,assigned_user_id,source) VALUES($1::uuid,$2::uuid,NULLIF($3,'')::uuid,NULLIF($4,'')::uuid,'escalation')`, orgID, conversationID, previousValue, assignedValue); err != nil {
			return err
		}
	}
	_, err = tx.Exec(ctx, `INSERT INTO conversation_escalations(org_id,conversation_id,source_message_id,rule_id,reason,sla_due_at) VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,$5,CASE WHEN $6 > 0 THEN now()+($6 * interval '1 minute') ELSE NULL END) ON CONFLICT(source_message_id) WHERE rule_id IS NOT NULL DO NOTHING`, orgID, conversationID, messageID, matched.ID, "Message matched escalation rule: "+matched.Name, matched.SLAMinutes)
	return err
}
