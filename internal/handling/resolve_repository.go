package handling

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

type Path string

const (
	PathTakeover    Path = "takeover"
	PathRoutingRule Path = "routing_rule"
	PathKnownAnswer Path = "known_answer"
	PathAgent       Path = "agent"
	PathHuman       Path = "human"
)

type ResponseMode string

const (
	ResponseModeHuman     ResponseMode = "human"
	ResponseModeDraftOnly ResponseMode = "draft_only"
	ResponseModeSafeAuto  ResponseMode = "safe_auto"
)

type Decision struct {
	Path                              Path
	RuleID, KnownAnswerReply, AgentID string
	AgentVersion                      int64
	AssigneeID                        *string
	Priority                          int
	SLAMinutes                        int
	ResponseMode                      ResponseMode
}

type Resolver interface {
	Resolve(context.Context, string, string, string) (Decision, error)
}

type PostgresResolver struct{ q db.Querier }

func NewPostgresResolver(q db.Querier) (*PostgresResolver, error) {
	if q == nil {
		return nil, fmt.Errorf("handling: resolve needs database")
	}
	return &PostgresResolver{q: q}, nil
}

func (r *PostgresResolver) Resolve(ctx context.Context, org, conversation, inbound string) (Decision, error) {
	var d Decision
	var ruleID, reply, agentID *string
	var version *int64
	err := r.q.QueryRow(ctx, `SELECT
	CASE WHEN public.inbound_requires_takeover(c.org_id,c.id,m.id) THEN 'takeover'
	WHEN rule.id IS NOT NULL THEN 'routing_rule'
	WHEN answer.reply IS NOT NULL THEN 'known_answer'
	WHEN p.response_mode<>'human' AND av.version IS NOT NULL THEN 'agent' ELSE 'human' END,
	COALESCE(p.response_mode,'human'),rule.id::text,answer.reply,a.id::text,av.version,rule.assigned_user_id::text,COALESCE(rule.priority,0),COALESCE(rule.sla_minutes,0)
	FROM messages m JOIN conversations c ON c.id=m.conversation_id AND c.org_id=m.org_id
	LEFT JOIN channel_policy_assignments x ON x.channel_account_id=c.account_id AND x.org_id=c.org_id AND x.is_default
	LEFT JOIN handling_policies p ON p.id=x.handling_policy_id AND p.org_id=x.org_id
	LEFT JOIN agents a ON a.id=p.agent_id AND a.org_id=p.org_id
	LEFT JOIN LATERAL(SELECT v.version FROM agent_activations z JOIN agent_versions v ON v.org_id=z.org_id AND v.agent_id=z.agent_id AND v.version=z.version WHERE z.org_id=a.org_id AND z.agent_id=a.id ORDER BY z.activated_at DESC,z.id DESC LIMIT 1) av ON true
	LEFT JOIN LATERAL(SELECT k.reply FROM policy_known_answer_phrases f JOIN policy_known_answers k ON k.id=f.answer_id AND k.org_id=f.org_id AND k.policy_id=f.policy_id WHERE f.org_id=p.org_id AND f.policy_id=p.id AND f.normalized_phrase=public.normalize_known_phrase(m.body_text) LIMIT 1) answer ON true
	LEFT JOIN LATERAL(SELECT e.id,e.assigned_user_id,e.priority,e.sla_minutes FROM escalation_rules e JOIN policy_escalation_rules pe ON pe.rule_id=e.id AND pe.org_id=e.org_id AND pe.policy_id=p.id WHERE e.org_id=c.org_id AND e.enabled AND position(lower(e.match_text) in lower(m.body_text))>0 ORDER BY e.priority DESC,e.created_at,e.id LIMIT 1) rule ON true
	WHERE m.org_id=$1::uuid AND c.id=$2::uuid AND m.id=$3::uuid AND m.direction='inbound'`, org, conversation, inbound).Scan(&d.Path, &d.ResponseMode, &ruleID, &reply, &agentID, &version, &d.AssigneeID, &d.Priority, &d.SLAMinutes)
	if err != nil {
		if err == pgx.ErrNoRows {
			return Decision{}, fmt.Errorf("handling: resolve inbound message: %w", err)
		}
		return Decision{}, fmt.Errorf("handling: resolve decision: %w", err)
	}
	if ruleID != nil {
		d.RuleID = *ruleID
	}
	if reply != nil {
		d.KnownAnswerReply = *reply
	}
	if agentID != nil {
		d.AgentID = *agentID
	}
	if version != nil {
		d.AgentVersion = *version
	}
	return d, nil
}
