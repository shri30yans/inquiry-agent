package handling

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

var (
	ErrAssigneeInactive      = errors.New("handling: escalation assignee is not an active workspace member")
	ErrEscalationNotFound    = errors.New("handling: escalation rule not found")
	ErrConversationNotFound  = errors.New("handling: conversation not found")
	ErrNoInboundMessage      = errors.New("handling: conversation has no inbound message")
	ErrInvalidTakeover       = errors.New("handling: invalid takeover request")
	ErrInvalidConversationID = errors.New("handling: invalid conversation id")
	ErrInvalidRule           = errors.New("handling: invalid escalation rule")
	ErrInvalidAssigneeID     = errors.New("handling: invalid escalation assignee id")
)

type EscalationRule struct {
	ID             string  `json:"id"`
	Name           string  `json:"name"`
	MatchText      string  `json:"match_text"`
	AssigneeUserID *string `json:"assignee_user_id"`
	AssigneeName   string  `json:"assignee_name"`
	Priority       int     `json:"priority"`
	SLAMinutes     int     `json:"sla_minutes"`
	Enabled        bool    `json:"enabled"`
}

type EscalationRuleInput struct {
	Name           string `json:"name"`
	MatchText      string `json:"match_text"`
	AssigneeUserID string `json:"assignee_user_id"`
	Priority       int    `json:"priority"`
	SLAMinutes     int    `json:"sla_minutes"`
}

type EscalationItem struct {
	ID             string     `json:"id"`
	ConversationID string     `json:"conversation_id"`
	Channel        string     `json:"channel"`
	Subject        string     `json:"subject"`
	Status         string     `json:"status"`
	ContactName    string     `json:"contact_name"`
	ContactAddress string     `json:"contact_address"`
	AssigneeUserID *string    `json:"assignee_user_id"`
	AssigneeName   string     `json:"assignee_name"`
	Reason         string     `json:"reason"`
	RuleName       string     `json:"rule_name"`
	CreatedAt      time.Time  `json:"created_at"`
	SLADueAt       *time.Time `json:"sla_due_at"`
}

type EscalationRepository struct {
	q      db.Querier
	tx     Transactions
	events OutboundEvents
}

func NewEscalationRepository(q db.Querier, tx Transactions, events OutboundEvents) (*EscalationRepository, error) {
	if q == nil || tx == nil || events == nil {
		return nil, errors.New("handling: escalation repository needs database, transactions and outbound events")
	}
	return &EscalationRepository{q: q, tx: tx, events: events}, nil
}

func (r *EscalationRepository) ListRules(ctx context.Context, org string) ([]EscalationRule, error) {
	rows, err := r.q.Query(ctx, `SELECT r.id::text,r.name,r.match_text,r.assigned_user_id::text,COALESCE(u.display_name,''),r.priority,r.sla_minutes,r.enabled FROM escalation_rules r LEFT JOIN users u ON u.id=r.assigned_user_id WHERE r.org_id=$1::uuid ORDER BY r.priority DESC,r.created_at,r.id`, org)
	if err != nil {
		return nil, fmt.Errorf("handling: list escalation rules: %w", err)
	}
	defer rows.Close()
	out := make([]EscalationRule, 0)
	for rows.Next() {
		var item EscalationRule
		if err := rows.Scan(&item.ID, &item.Name, &item.MatchText, &item.AssigneeUserID, &item.AssigneeName, &item.Priority, &item.SLAMinutes, &item.Enabled); err != nil {
			return nil, fmt.Errorf("handling: scan escalation rule: %w", err)
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("handling: read escalation rules: %w", err)
	}
	return out, nil
}

func (r *EscalationRepository) CreateRule(ctx context.Context, org string, in EscalationRuleInput) (string, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.MatchText = strings.TrimSpace(in.MatchText)
	in.AssigneeUserID = strings.TrimSpace(in.AssigneeUserID)
	if len(in.Name) == 0 || len(in.Name) > 120 || len(in.MatchText) == 0 || len(in.MatchText) > 200 || in.Priority < 0 || in.Priority > 1000 || in.SLAMinutes < 0 || in.SLAMinutes > 10080 {
		return "", ErrInvalidRule
	}
	if in.AssigneeUserID != "" {
		if ids.Validate(in.AssigneeUserID) != nil {
			return "", ErrInvalidAssigneeID
		}
		var active bool
		if err := r.q.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM organization_memberships m JOIN users u ON u.id=m.user_id WHERE m.org_id=$1::uuid AND m.user_id=$2::uuid AND m.status='active' AND u.status='active')`, org, in.AssigneeUserID).Scan(&active); err != nil {
			return "", err
		}
		if !active {
			return "", ErrAssigneeInactive
		}
	}
	var id string
	err := r.q.QueryRow(ctx, `INSERT INTO escalation_rules(org_id,name,match_text,assigned_user_id,priority,sla_minutes) VALUES($1::uuid,$2,$3,NULLIF($4,'')::uuid,$5,$6) RETURNING id::text`, org, in.Name, in.MatchText, in.AssigneeUserID, in.Priority, in.SLAMinutes).Scan(&id)
	return id, err
}

func (r *EscalationRepository) DeleteRule(ctx context.Context, org, id string) error {
	result, err := r.q.Exec(ctx, `DELETE FROM escalation_rules WHERE id=$1::uuid AND org_id=$2::uuid`, id, org)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return ErrEscalationNotFound
	}
	return nil
}

func (r *EscalationRepository) Queue(ctx context.Context, org, view string) ([]EscalationItem, error) {
	rows, err := r.q.Query(ctx, `SELECT e.id::text,c.id::text,c.channel,c.subject,c.status,COALESCE(contact.from_name,''),COALESCE(contact.from_addr::text,contact.to_addrs[1]::text,''),c.assignee_user_id::text,COALESCE(NULLIF(u.display_name,''),u.email::text,''),e.reason,COALESCE(rule.name,''),e.created_at,e.sla_due_at
	FROM conversation_escalations e JOIN conversations c ON c.id=e.conversation_id AND c.org_id=e.org_id LEFT JOIN users u ON u.id=c.assignee_user_id LEFT JOIN escalation_rules rule ON rule.id=e.rule_id
	LEFT JOIN LATERAL(SELECT from_name,from_addr,to_addrs FROM messages WHERE org_id=e.org_id AND conversation_id=e.conversation_id AND direction='inbound' ORDER BY sent_at,created_at LIMIT 1)contact ON true
	WHERE e.org_id=$1::uuid AND (($2='active' AND c.status='needs_attention') OR $2='history') AND ($2='history' OR NOT EXISTS(SELECT 1 FROM conversation_escalations newer WHERE newer.org_id=e.org_id AND newer.conversation_id=e.conversation_id AND (newer.created_at,newer.id)>(e.created_at,e.id)))
	ORDER BY CASE WHEN e.sla_due_at IS NOT NULL AND e.sla_due_at<=now() AND c.status='needs_attention' THEN 0 WHEN e.sla_due_at IS NOT NULL AND c.status='needs_attention' THEN 1 ELSE 2 END,e.sla_due_at ASC NULLS LAST,e.created_at DESC LIMIT 500`, org, view)
	if err != nil {
		return nil, fmt.Errorf("handling: list escalations: %w", err)
	}
	defer rows.Close()
	out := make([]EscalationItem, 0)
	for rows.Next() {
		var item EscalationItem
		if err := rows.Scan(&item.ID, &item.ConversationID, &item.Channel, &item.Subject, &item.Status, &item.ContactName, &item.ContactAddress, &item.AssigneeUserID, &item.AssigneeName, &item.Reason, &item.RuleName, &item.CreatedAt, &item.SLADueAt); err != nil {
			return nil, fmt.Errorf("handling: scan escalation: %w", err)
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("handling: read escalations: %w", err)
	}
	return out, nil
}

func (r *EscalationRepository) TakeOver(ctx context.Context, org, conversationID, actor, reason string, assignee *string, sla int) (string, error) {
	if ids.Validate(conversationID) != nil {
		return "", ErrInvalidConversationID
	}
	reason = strings.TrimSpace(reason)
	if len(reason) == 0 || len(reason) > 500 || sla < 0 || sla > 10080 {
		return "", ErrInvalidTakeover
	}
	if assignee != nil && *assignee != "" {
		if ids.Validate(*assignee) != nil {
			return "", ErrInvalidTakeover
		}
		var active bool
		if err := r.q.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM organization_memberships m JOIN users u ON u.id=m.user_id WHERE m.org_id=$1::uuid AND m.user_id=$2::uuid AND m.status='active' AND u.status='active')`, org, *assignee).Scan(&active); err != nil {
			return "", err
		}
		if !active {
			return "", ErrAssigneeInactive
		}
	}
	var id string
	err := r.tx.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		var previous *string
		if err := tx.QueryRow(ctx, `SELECT assignee_user_id::text FROM conversations WHERE id=$1::uuid AND org_id=$2::uuid FOR UPDATE`, conversationID, org).Scan(&previous); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrConversationNotFound
			}
			return err
		}
		var message string
		if err := tx.QueryRow(ctx, `SELECT id::text FROM messages WHERE conversation_id=$1::uuid AND org_id=$2::uuid AND direction='inbound' ORDER BY sent_at DESC,created_at DESC LIMIT 1`, conversationID, org).Scan(&message); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNoInboundMessage
			}
			return err
		}
		var current *string
		if err := tx.QueryRow(ctx, `UPDATE conversations SET status='needs_attention',human_takeover=true,assignee_user_id=CASE WHEN $3 THEN NULLIF($4,'')::uuid ELSE assignee_user_id END,resolved_at=NULL WHERE id=$1::uuid AND org_id=$2::uuid RETURNING assignee_user_id::text`, conversationID, org, assignee != nil, deref(assignee)).Scan(&current); err != nil {
			return err
		}
		if value(previous) != value(current) {
			if _, err := tx.Exec(ctx, `INSERT INTO conversation_assignment_events(org_id,conversation_id,previous_user_id,assigned_user_id,actor_user_id,source) VALUES($1::uuid,$2::uuid,NULLIF($3,'')::uuid,NULLIF($4,'')::uuid,$5::uuid,'manual')`, org, conversationID, value(previous), value(current), actor); err != nil {
				return err
			}
		}
		if err := tx.QueryRow(ctx, `INSERT INTO conversation_escalations(org_id,conversation_id,source_message_id,reason,sla_due_at) VALUES($1::uuid,$2::uuid,$3::uuid,$4,CASE WHEN $5>0 THEN now()+($5*interval '1 minute') ELSE NULL END) RETURNING id::text`, org, conversationID, message, reason, sla).Scan(&id); err != nil {
			return err
		}
		if _, err := r.events.Record(ctx, tx, org, "conversation_handoff", handoffEvent{ConversationID: conversationID, SourceMessageID: message, Reason: reason}); err != nil {
			return fmt.Errorf("handling: record takeover outbound event: %w", err)
		}
		return nil
	})
	return id, err
}

type handoffEvent struct {
	ConversationID  string `json:"conversation_id"`
	SourceMessageID string `json:"source_message_id"`
	Reason          string `json:"reason"`
}

func deref(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}
func value(v *string) string { return deref(v) }
