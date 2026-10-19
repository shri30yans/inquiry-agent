package agents

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/zyphrlabs/inquiry-agent/internal/runtime"

	"github.com/jackc/pgx/v5"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

const (
	historyRecentCandidateLimit   = 64
	historyRelevantCandidateLimit = 64
	historyEarlierMessageMaxBytes = 16 * 1024
)

// TransactionRunner runs assistant writes in a database transaction.
type TransactionRunner interface {
	Tx(ctx context.Context, fn func(ctx context.Context, tx db.Querier) error) error
}

// PostgresRepository persists assistant drafts and retrieves their source data.
type PostgresRepository struct {
	q  db.Querier
	tx TransactionRunner
}

// NewPostgresRepository constructs the PostgreSQL assistant repository.
func NewPostgresRepository(q db.Querier, tx TransactionRunner) (*PostgresRepository, error) {
	if q == nil || tx == nil {
		return nil, errors.New("agents: database querier and transaction runner are required")
	}
	return &PostgresRepository{q: q, tx: tx}, nil
}

// Pending returns the newest inbound messages eligible for a suggestion.
func (r *PostgresRepository) Pending(ctx context.Context, limit, maxAttempts int) ([]runtime.Candidate, error) {
	rows, err := r.q.Query(ctx, `
		SELECT m.id::text,m.org_id::text,c.account_id::text,c.id::text,c.channel,c.subject,p.id::text,a.id::text,
		       av.version,av.allowed_tools,av.qualification_fields,av.instructions,av.safety_rules,p.response_mode,p.handoff_message,
		       m.body_text
		FROM messages m
		JOIN conversations c ON c.id=m.conversation_id
		JOIN organizations tenant ON tenant.id=m.org_id AND tenant.status='active'
		JOIN channel_accounts ca ON ca.id=c.account_id AND ca.org_id=c.org_id
		JOIN channel_policy_assignments assignment ON assignment.channel_account_id=ca.id AND assignment.org_id=ca.org_id AND assignment.is_default
		JOIN handling_policies p ON p.id=assignment.handling_policy_id AND p.org_id=ca.org_id
		JOIN agents a ON a.id=p.agent_id AND a.org_id=ca.org_id
		JOIN LATERAL (SELECT version FROM agent_activations active WHERE active.org_id=a.org_id AND active.agent_id=a.id ORDER BY activated_at DESC,id DESC LIMIT 1) activation ON true
		JOIN agent_versions av ON av.org_id=a.org_id AND av.agent_id=a.id AND av.version=activation.version
		WHERE m.direction='inbound' AND c.status='open' AND NOT public.inbound_requires_takeover(c.org_id,c.id,m.id)
		  AND p.response_mode <> 'human'
		  AND public.inbound_workflows_ready(m.id,m.org_id)
 AND NOT EXISTS(SELECT 1 FROM policy_known_answer_phrases f WHERE f.org_id=p.org_id AND f.policy_id=p.id AND f.normalized_phrase=public.normalize_known_phrase(m.body_text))
		  AND (c.channel<>'email' OR p.response_mode<>'safe_auto' OR (
		       m.from_addr IS NOT NULL
		       AND lower(btrim(m.from_addr::text))<>lower(btrim(ca.from_address::text))
		       AND lower(COALESCE(NULLIF(m.headers->>'Auto-Submitted',''),'no'))='no'
		       AND NULLIF(btrim(m.headers->>'List-Id'),'') IS NULL
		       AND lower(split_part(m.from_addr::text,'@',1)) NOT IN ('no-reply','noreply','mailer-daemon','postmaster')
		       AND position(lower(btrim(ca.from_address::text)) in lower(COALESCE(NULLIF(m.headers->>'Reply-To',''),m.from_addr::text)))=0
		  ))
		  AND m.id=(SELECT latest.id FROM messages latest WHERE latest.conversation_id=c.id AND latest.direction='inbound'
		            ORDER BY latest.received_at DESC,latest.created_at DESC,latest.id DESC LIMIT 1)
		  AND NOT EXISTS(SELECT 1 FROM messages sent WHERE sent.conversation_id=c.id AND sent.direction='outbound'
		      AND sent.delivery_status<>'failed' AND (sent.source_message_id=m.id OR
		          (sent.source_message_id IS NULL AND sent.created_at>=m.created_at)))
		  AND NOT EXISTS(SELECT 1 FROM drafts d WHERE d.source_message_id=m.id)
		  AND NOT EXISTS(SELECT 1 FROM assistant_draft_attempts f WHERE f.source_message_id=m.id
		                 AND (f.attempts >= $2 OR f.next_attempt_at > now() OR f.lease_expires_at>now()))
		ORDER BY m.received_at,m.id LIMIT $1`, limit, maxAttempts)
	if err != nil {
		return nil, fmt.Errorf("agents: query pending messages: %w", err)
	}
	defer rows.Close()

	items := make([]runtime.Candidate, 0)
	for rows.Next() {
		var item runtime.Candidate
		var fields []byte
		if err := rows.Scan(&item.MessageID, &item.OrgID, &item.AccountID, &item.ConversationID, &item.Channel, &item.Subject, &item.HandlingPolicyID, &item.AgentID, &item.AgentVersion, &item.AllowedTools, &fields, &item.AgentGuidance, &item.SafetyRules, &item.ResponseMode, &item.HandoffMessage, &item.MessageText); err != nil {
			return nil, fmt.Errorf("agents: scan pending message: %w", err)
		}
		if err := json.Unmarshal(fields, &item.QualificationFields); err != nil {
			return nil, fmt.Errorf("agents: decode qualification fields: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("agents: read pending messages: %w", err)
	}
	return items, nil
}

func (r *PostgresRepository) CandidateCurrent(ctx context.Context, item runtime.Candidate) (bool, error) {
	var current bool
	err := r.q.QueryRow(ctx, `SELECT EXISTS(
		SELECT 1 FROM messages m JOIN conversations c ON c.id=m.conversation_id AND c.org_id=m.org_id
		JOIN channel_accounts ca ON ca.id=c.account_id AND ca.org_id=c.org_id
		JOIN channel_policy_assignments assignment ON assignment.channel_account_id=ca.id AND assignment.org_id=ca.org_id AND assignment.is_default
		JOIN handling_policies p ON p.id=assignment.handling_policy_id AND p.org_id=ca.org_id
		JOIN agents a ON a.id=p.agent_id AND a.org_id=ca.org_id
		JOIN LATERAL(SELECT version FROM agent_activations WHERE org_id=a.org_id AND agent_id=a.id ORDER BY activated_at DESC,id DESC LIMIT 1) active ON true
		JOIN agent_versions av ON av.org_id=a.org_id AND av.agent_id=a.id AND av.version=active.version
		WHERE m.id=$1::uuid AND m.org_id=$2::uuid AND c.status='open' AND NOT public.inbound_requires_takeover(c.org_id,c.id,m.id)
		AND m.id=(SELECT latest.id FROM messages latest WHERE latest.conversation_id=c.id AND latest.direction='inbound' ORDER BY latest.received_at DESC,latest.created_at DESC,latest.id DESC LIMIT 1)
		AND NOT EXISTS(SELECT 1 FROM policy_known_answer_phrases f WHERE f.org_id=p.org_id AND f.policy_id=p.id AND f.normalized_phrase=public.normalize_known_phrase(m.body_text))
		AND p.id=$3::uuid AND a.id=$4::uuid AND active.version=$5 AND p.response_mode=$6 AND av.instructions=$7 AND av.safety_rules=$8 AND p.handoff_message=$9
	)`, item.MessageID, item.OrgID, item.HandlingPolicyID, item.AgentID, item.AgentVersion, item.ResponseMode, item.AgentGuidance, item.SafetyRules, item.HandoffMessage).Scan(&current)
	return current, err
}

// Claim fences concurrent workers before any paid model request. A crashed
// claim consumes a bounded attempt; only its token may save or record failure.
func (r *PostgresRepository) Claim(ctx context.Context, item runtime.Candidate, maxAttempts int) (runtime.Candidate, bool, error) {
	token := ids.New()
	var claimed string
	err := r.q.QueryRow(ctx, `INSERT INTO assistant_draft_attempts
		(source_message_id,org_id,attempts,last_error,next_attempt_at,claim_token,lease_expires_at)
		SELECT m.id,m.org_id,1,'',now(),$3::uuid,now()+interval '2 minutes'
		FROM messages m JOIN conversations c ON c.id=m.conversation_id AND c.org_id=m.org_id
		JOIN organizations o ON o.id=m.org_id AND o.status='active'
		WHERE m.id=$1::uuid AND m.org_id=$2::uuid AND c.status='open' AND NOT public.inbound_requires_takeover(c.org_id,c.id,m.id)
		  AND public.inbound_workflows_ready(m.id,m.org_id)
		  AND m.id=(SELECT latest.id FROM messages latest WHERE latest.conversation_id=c.id AND latest.direction='inbound'
		            ORDER BY latest.received_at DESC,latest.created_at DESC,latest.id DESC LIMIT 1)
		  AND NOT EXISTS(SELECT 1 FROM messages sent WHERE sent.conversation_id=c.id AND sent.direction='outbound'
		      AND sent.delivery_status<>'failed' AND (sent.source_message_id=m.id OR
		          (sent.source_message_id IS NULL AND sent.created_at>=m.created_at)))
		  AND NOT EXISTS(SELECT 1 FROM drafts d WHERE d.source_message_id=m.id)
		ON CONFLICT(source_message_id) DO UPDATE SET
		  attempts=assistant_draft_attempts.attempts+1,claim_token=EXCLUDED.claim_token,
		  lease_expires_at=EXCLUDED.lease_expires_at,last_error='',updated_at=now()
		WHERE assistant_draft_attempts.org_id=EXCLUDED.org_id
		  AND assistant_draft_attempts.attempts<$4
		  AND assistant_draft_attempts.next_attempt_at<=now()
		  AND (assistant_draft_attempts.lease_expires_at IS NULL OR assistant_draft_attempts.lease_expires_at<=now())
		RETURNING claim_token::text`, item.MessageID, item.OrgID, token, maxAttempts).Scan(&claimed)
	if errors.Is(err, pgx.ErrNoRows) {
		return item, false, nil
	}
	if err != nil {
		return item, false, fmt.Errorf("agents: generation claim: %w", err)
	}
	item.ClaimToken = claimed
	return item, true, nil
}

// ReleaseClaim drops a worker's lease when authority changed before a draft
// could be saved. The attempt remains bounded, but the next inbound can run.
func (r *PostgresRepository) ReleaseClaim(ctx context.Context, item runtime.Candidate) error {
	if item.ClaimToken == "" {
		return nil
	}
	_, err := r.q.Exec(ctx, `UPDATE assistant_draft_attempts SET claim_token=NULL,lease_expires_at=NULL,updated_at=now()
		WHERE source_message_id=$1::uuid AND org_id=$2::uuid AND claim_token=$3::uuid`, item.MessageID, item.OrgID, item.ClaimToken)
	return err
}

// Knowledge searches the published knowledge owned by one organization.
// SaveDraft writes a suggestion only if its source message and settings remain current.
// RecordFailure stores a bounded retry delay for a failed model request.
func (r *PostgresRepository) RecordFailure(ctx context.Context, item runtime.Candidate, reason string) error {
	if item.ClaimToken != "" {
		_, err := r.q.Exec(ctx, `UPDATE assistant_draft_attempts SET
			last_error=$4,next_attempt_at=now()+interval '1 minute'*power(5,least(attempts-1,3)),
			claim_token=NULL,lease_expires_at=NULL,updated_at=now()
			WHERE source_message_id=$1::uuid AND org_id=$2::uuid AND claim_token=$3::uuid`,
			item.MessageID, item.OrgID, item.ClaimToken, reason)
		return err
	}
	_, err := r.q.Exec(ctx, `
		INSERT INTO assistant_draft_attempts(source_message_id,org_id,attempts,last_error,next_attempt_at)
		VALUES($1::uuid,$2::uuid,1,$3,now()+interval '1 minute')
		ON CONFLICT(source_message_id) DO UPDATE SET
			attempts=assistant_draft_attempts.attempts+1,
			last_error=EXCLUDED.last_error,
			next_attempt_at=now()+interval '1 minute' * power(5,assistant_draft_attempts.attempts),
			updated_at=now()`, item.MessageID, item.OrgID, reason)
	if err != nil {
		return fmt.Errorf("agents: record failed attempt: %w", err)
	}
	return nil
}
