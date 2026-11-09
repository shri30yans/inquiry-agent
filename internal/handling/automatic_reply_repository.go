package handling

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

// AutomaticReplyPolicy is the handling boundary used by delivery before it
// reserves a queued automatic reply.
type AutomaticReplyPolicy interface {
	Decide(context.Context, db.Querier, string, string, string, string) (AutomaticReplyDecision, error)
}

type AutomaticReplyPath string

const (
	AutomaticReplySkip    AutomaticReplyPath = "skip"
	AutomaticReplySend    AutomaticReplyPath = "send"
	AutomaticReplyHandoff AutomaticReplyPath = "handoff"
)

type AutomaticReplyDecision struct {
	Path    AutomaticReplyPath
	Message string
}

type PostgresAutomaticReplyPolicy struct{}

func NewPostgresAutomaticReplyPolicy() *PostgresAutomaticReplyPolicy {
	return &PostgresAutomaticReplyPolicy{}
}

// Decide checks and locks the selected policy and its agent snapshot before delivery reserves a queued automatic reply.
func (*PostgresAutomaticReplyPolicy) Decide(ctx context.Context, tx db.Querier, orgID, conversationID, draftID, latestInboundID string) (AutomaticReplyDecision, error) {
	resolver, err := NewPostgresResolver(tx)
	if err != nil {
		return AutomaticReplyDecision{}, err
	}
	decision, err := resolver.Resolve(ctx, orgID, conversationID, latestInboundID)
	if err != nil {
		return AutomaticReplyDecision{}, err
	}
	var intent string
	if err := tx.QueryRow(ctx, `SELECT reply_intent FROM drafts WHERE id=$1::uuid AND org_id=$2::uuid AND conversation_id=$3::uuid`, draftID, orgID, conversationID).Scan(&intent); err != nil {
		return AutomaticReplyDecision{}, fmt.Errorf("handling: read automatic reply intent: %w", err)
	}
	handoff := intent == "team_followup"
	if handoff && decision.Path != PathAgent && decision.Path != PathTakeover {
		return AutomaticReplyDecision{Path: AutomaticReplySkip}, nil
	}
	if !handoff && decision.Path != PathAgent && decision.Path != PathKnownAnswer {
		return AutomaticReplyDecision{Path: AutomaticReplySkip}, nil
	}
	policyRows, err := tx.Query(ctx, `SELECT p.id FROM handling_policies p
		JOIN channel_policy_assignments a ON a.handling_policy_id=p.id AND a.org_id=p.org_id AND a.is_default
		JOIN conversations c ON c.account_id=a.channel_account_id AND c.org_id=a.org_id
		WHERE c.id=$1::uuid AND c.org_id=$2::uuid FOR UPDATE OF p,a`, conversationID, orgID)
	if err != nil {
		return AutomaticReplyDecision{}, fmt.Errorf("handling: lock automatic reply policy: %w", err)
	}
	policyRows.Close()
	if err := policyRows.Err(); err != nil {
		return AutomaticReplyDecision{}, fmt.Errorf("handling: read automatic reply policy locks: %w", err)
	}
	agentRows, err := tx.Query(ctx, `SELECT s.id FROM agents s
		JOIN handling_policies p ON p.agent_id=s.id AND p.org_id=s.org_id
		JOIN channel_policy_assignments a ON a.handling_policy_id=p.id AND a.org_id=p.org_id AND a.is_default
		JOIN conversations c ON c.account_id=a.channel_account_id AND c.org_id=a.org_id
		WHERE c.id=$1::uuid AND c.org_id=$2::uuid FOR SHARE OF s`, conversationID, orgID)
	if err != nil {
		return AutomaticReplyDecision{}, fmt.Errorf("handling: lock automatic reply agent: %w", err)
	}
	agentRows.Close()
	if err := agentRows.Err(); err != nil {
		return AutomaticReplyDecision{}, fmt.Errorf("handling: read automatic reply agent locks: %w", err)
	}
	var replyMessage string
	err = tx.QueryRow(ctx, `SELECT p.handoff_message
		FROM drafts d JOIN conversations c ON c.id=d.conversation_id AND c.org_id=d.org_id
		JOIN channel_accounts a ON a.id=c.account_id AND a.org_id=c.org_id AND a.status='active'
		JOIN channel_policy_assignments assignment ON assignment.channel_account_id=a.id AND assignment.org_id=a.org_id AND assignment.is_default
		JOIN handling_policies p ON p.org_id=a.org_id AND p.id=assignment.handling_policy_id
		LEFT JOIN agents s ON s.org_id=p.org_id AND s.id=p.agent_id
		LEFT JOIN LATERAL(SELECT x.version FROM agent_activations x WHERE x.org_id=s.org_id AND x.agent_id=s.id ORDER BY x.activated_at DESC,x.id DESC LIMIT 1) active ON true
		LEFT JOIN agent_versions av ON av.org_id=s.org_id AND av.agent_id=s.id AND av.version=active.version
		JOIN messages m ON m.id=d.source_message_id AND m.org_id=d.org_id AND m.conversation_id=c.id AND m.direction='inbound'
		WHERE d.id=$1::uuid AND d.source_message_id=$2::uuid AND d.status='proposed' AND d.auto_reply_state='queued'
		AND c.status='open' AND c.human_takeover=false AND p.response_mode='safe_auto'
		AND (($3::boolean AND d.reply_intent='team_followup' AND d.source='agent' AND s.id IS NOT NULL AND av.version IS NOT NULL AND (d.policy_snapshot-'tool_evidence')=jsonb_build_object('policy_id',p.id::text,'agent_id',s.id::text,'agent_version',av.version,'response_mode',p.response_mode,'instructions',av.instructions,'safety_rules',av.safety_rules,'handoff_message',p.handoff_message))
		OR (NOT $3::boolean AND d.reply_intent<>'team_followup' AND d.source='agent' AND s.id IS NOT NULL AND av.version IS NOT NULL AND (d.policy_snapshot-'tool_evidence')=jsonb_build_object('policy_id',p.id::text,'agent_id',s.id::text,'agent_version',av.version,'response_mode',p.response_mode,'instructions',av.instructions,'safety_rules',av.safety_rules,'handoff_message',p.handoff_message))
		OR (NOT $3::boolean AND d.source='known_answer' AND EXISTS(SELECT 1 FROM policy_known_answers k JOIN policy_known_answer_phrases f ON f.answer_id=k.id AND f.policy_id=k.policy_id AND f.org_id=k.org_id WHERE k.org_id=p.org_id AND k.policy_id=p.id AND d.body_text=k.reply AND f.normalized_phrase=public.normalize_known_phrase(m.body_text) AND d.policy_snapshot=jsonb_build_object('kind','known_answer','policy_id',p.id::text,'response_mode',p.response_mode,'answer_id',k.id::text,'reply',k.reply,'phrase',f.normalized_phrase))))
		AND inbound_workflows_ready(m.id,m.org_id)
		AND (d.channel<>'whatsapp' OR (m.sent_at<=now() AND m.sent_at>now()-interval '24 hours'))
		AND (d.channel<>'email' OR (m.from_addr IS NOT NULL AND lower(btrim(COALESCE(NULLIF(m.headers->>'Reply-To',''),m.from_addr::text)))<>lower(btrim(a.from_address::text)) AND lower(COALESCE(NULLIF(m.headers->>'Auto-Submitted',''),'no'))='no' AND NULLIF(btrim(m.headers->>'List-Id'),'') IS NULL AND lower(split_part(COALESCE(NULLIF(m.headers->>'Reply-To',''),m.from_addr::text),'@',1)) NOT IN ('no-reply','noreply','mailer-daemon','postmaster') AND position(lower(btrim(a.from_address::text)) in lower(COALESCE(NULLIF(m.headers->>'Reply-To',''),m.from_addr::text)))=0))
		AND (d.channel<>'email' OR a.outbox_status='connected')
		FOR UPDATE OF assignment,p,a`, draftID, latestInboundID, handoff).Scan(&replyMessage)
	if errors.Is(err, pgx.ErrNoRows) {
		return AutomaticReplyDecision{Path: AutomaticReplySkip}, nil
	}
	if err != nil {
		return AutomaticReplyDecision{}, fmt.Errorf("handling: validate queued automatic reply: %w", err)
	}
	if handoff {
		return AutomaticReplyDecision{Path: AutomaticReplyHandoff, Message: replyMessage}, nil
	}
	return AutomaticReplyDecision{Path: AutomaticReplySend}, nil
}

func AutomaticHandoffState(ctx context.Context, tx db.Querier, draftID, latestInboundID string) (bool, bool, error) {
	var latest, shouldEscalate bool
	err := tx.QueryRow(ctx, `SELECT d.source_message_id=$2::uuid,
		d.reply_intent='team_followup' AND c.status='open' AND c.human_takeover=false AND p.response_mode='safe_auto'
		FROM drafts d JOIN conversations c ON c.id=d.conversation_id AND c.org_id=d.org_id
		JOIN channel_accounts ca ON ca.id=c.account_id AND ca.org_id=c.org_id
		JOIN channel_policy_assignments assignment ON assignment.channel_account_id=ca.id AND assignment.org_id=ca.org_id AND assignment.is_default
		JOIN handling_policies p ON p.org_id=ca.org_id AND p.id=assignment.handling_policy_id
		WHERE d.id=$1::uuid AND d.auto_reply_state='queued'`, draftID, latestInboundID).Scan(&latest, &shouldEscalate)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, false, nil
	}
	if err != nil {
		return false, false, fmt.Errorf("handling: inspect pending automatic handoff: %w", err)
	}
	return latest, shouldEscalate, nil
}

func MarkAutomaticHandoff(ctx context.Context, tx db.Querier, events OutboundEvents, orgID, conversationID, sourceMessageID, reason string) error {
	if _, err := tx.Exec(ctx, `UPDATE conversations SET status='needs_attention',human_takeover=true,resolved_at=NULL WHERE id=$1::uuid AND org_id=$2::uuid`, conversationID, orgID); err != nil {
		return fmt.Errorf("handling: take over conversation after automatic handoff: %w", err)
	}
	command, err := tx.Exec(ctx, `INSERT INTO conversation_escalations(org_id,conversation_id,source_message_id,reason,sla_due_at)
		SELECT $1::uuid,$2::uuid,$3::uuid,$4,NULL WHERE NOT EXISTS(SELECT 1 FROM conversation_escalations WHERE source_message_id=$3::uuid)`, orgID, conversationID, sourceMessageID, reason)
	if err != nil {
		return fmt.Errorf("handling: record automatic handoff: %w", err)
	}
	if command.RowsAffected() > 0 {
		if _, err := events.Record(ctx, tx, orgID, "conversation_handoff", handoffEvent{ConversationID: conversationID, SourceMessageID: sourceMessageID, Reason: reason}); err != nil {
			return fmt.Errorf("handling: record automatic handoff outbound event: %w", err)
		}
	}
	return nil
}
