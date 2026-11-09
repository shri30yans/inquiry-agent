package agents

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
	"github.com/zyphrlabs/inquiry-agent/internal/runtime"
)

// groundingRecord is stored with each draft so a reviewer, and the test lab,
// can see exactly what was checked and why the reply was or was not sent.
type groundingRecord struct {
	Segments      []Segment     `json:"segments"`
	Findings      []Finding     `json:"findings"`
	Checks        []Check       `json:"checks"`
	Verification  *Verification `json:"verification,omitempty"`
	VerifierError string        `json:"verifier_error,omitempty"`
	Hold          *Hold         `json:"hold,omitempty"`
}

func (r *PostgresRepository) SaveDraft(ctx context.Context, item runtime.Candidate, outcome Outcome) (bool, error) {
	proposal, disposition := outcome.Proposal, outcome.Disposition
	intent, body, autoState, requestID := disposition.Intent, disposition.Body, disposition.State, disposition.RequestID
	knowledge := outcome.CitedFacts()
	groundingJSON, err := json.Marshal(groundingRecord{
		Segments: nonNil(proposal.Segments), Findings: nonNil(outcome.Findings), Checks: nonNil(outcome.Checks),
		Verification: outcome.Verification, VerifierError: outcome.VerifierError, Hold: disposition.Hold,
	})
	if err != nil {
		return false, fmt.Errorf("agents: encode grounding record: %w", err)
	}
	digest := sha256.Sum256([]byte(body))
	contentHash := hex.EncodeToString(digest[:])
	contextJSON, err := json.Marshal(knowledge)
	if err != nil {
		return false, fmt.Errorf("agents: encode knowledge context: %w", err)
	}
	if proposal.Unanswered == nil {
		proposal.Unanswered = []string{}
	}
	toolEvidenceJSON, err := json.Marshal(nonNil(proposal.ToolEvidence))
	if err != nil {
		return false, fmt.Errorf("agents: encode tool evidence: %w", err)
	}
	saved := false
	err = r.tx.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		// Inbound ingestion locks the conversation before inserting its message.
		// Acquire the same lock in its own statement, then validate in the next
		// statement so READ COMMITTED gets a fresh snapshot after any lock wait.
		var lockedConversation string
		lockErr := tx.QueryRow(ctx, `SELECT c.id::text FROM conversations c
			JOIN channel_accounts ca ON ca.id=c.account_id AND ca.org_id=c.org_id
			JOIN channel_policy_assignments assignment ON assignment.channel_account_id=ca.id AND assignment.org_id=ca.org_id AND assignment.is_default
			JOIN handling_policies p ON p.id=assignment.handling_policy_id AND p.org_id=ca.org_id
			JOIN agents a ON a.id=p.agent_id AND a.org_id=ca.org_id
			JOIN LATERAL (SELECT version FROM agent_activations active WHERE active.org_id=a.org_id AND active.agent_id=a.id ORDER BY activated_at DESC,id DESC LIMIT 1) activation ON true
			WHERE c.id=$2::uuid AND c.org_id=$1::uuid AND c.account_id=$3::uuid AND c.channel=$4
			FOR UPDATE OF c`, item.OrgID, item.ConversationID, item.AccountID, item.Channel).Scan(&lockedConversation)
		if errors.Is(lockErr, pgx.ErrNoRows) {
			return nil
		}
		if lockErr != nil {
			return fmt.Errorf("agents: lock conversation before saving draft: %w", lockErr)
		}
		// Hold the policy stable through validation and commit. A separate
		// statement after taking the conversation lock observes any policy
		// update that committed while we waited, using the sender's lock order.
		var lockedPolicyID, lockedAgentID, lockedResponseMode string
		var lockedVersion int64
		policyErr := tx.QueryRow(ctx, `SELECT p.id::text,a.id::text,p.response_mode,activation.version FROM channel_accounts ca
			JOIN channel_policy_assignments assignment ON assignment.channel_account_id=ca.id AND assignment.org_id=ca.org_id AND assignment.is_default
			JOIN handling_policies p ON p.id=assignment.handling_policy_id AND p.org_id=ca.org_id
			JOIN agents a ON a.org_id=p.org_id AND a.id=p.agent_id
			JOIN LATERAL (SELECT version FROM agent_activations active WHERE active.org_id=a.org_id AND active.agent_id=a.id ORDER BY activated_at DESC,id DESC LIMIT 1) activation ON true
			WHERE ca.org_id=$1::uuid AND ca.id=$2::uuid FOR SHARE OF assignment,p,a`, item.OrgID, item.AccountID).Scan(&lockedPolicyID, &lockedAgentID, &lockedResponseMode, &lockedVersion)
		if errors.Is(policyErr, pgx.ErrNoRows) {
			return nil
		}
		if policyErr != nil {
			return fmt.Errorf("agents: lock policy before saving draft: %w", policyErr)
		}
		if lockedPolicyID != item.HandlingPolicyID || lockedAgentID != item.AgentID || lockedResponseMode != item.ResponseMode || lockedVersion != item.AgentVersion {
			return nil
		}
		if item.ClaimToken != "" {
			var owned string
			claimErr := tx.QueryRow(ctx, `SELECT claim_token::text FROM assistant_draft_attempts
				WHERE source_message_id=$1::uuid AND org_id=$2::uuid AND claim_token=$3::uuid
				AND lease_expires_at>now() FOR UPDATE`, item.MessageID, item.OrgID, item.ClaimToken).Scan(&owned)
			if errors.Is(claimErr, pgx.ErrNoRows) {
				return nil
			}
			if claimErr != nil {
				return claimErr
			}
		}
		result, execErr := tx.Exec(ctx, `
		WITH valid_context AS MATERIALIZED (
		    SELECT c.id
		    FROM conversations c
			JOIN channel_accounts ca ON ca.id=c.account_id AND ca.org_id=c.org_id
			JOIN channel_policy_assignments assignment ON assignment.channel_account_id=ca.id AND assignment.org_id=ca.org_id AND assignment.is_default
			JOIN handling_policies p ON p.id=assignment.handling_policy_id AND p.org_id=ca.org_id
			JOIN agents a ON a.org_id=p.org_id AND a.id=p.agent_id
			JOIN LATERAL (SELECT version FROM agent_activations active WHERE active.org_id=a.org_id AND active.agent_id=a.id ORDER BY activated_at DESC,id DESC LIMIT 1) activation ON true
			JOIN agent_versions av ON av.org_id=a.org_id AND av.agent_id=a.id AND av.version=activation.version
		    WHERE c.id=$2::uuid AND c.org_id=$1::uuid AND c.channel=$3 AND c.account_id=$19::uuid AND c.status='open' AND NOT public.inbound_requires_takeover(c.org_id,c.id,$11::uuid)
		      AND p.response_mode=$13
		      AND p.response_mode <> 'human'
		      AND activation.version=$23
		      AND av.instructions=$14
			      AND p.handoff_message=$15
			      AND p.id=$20::uuid AND a.id=$21::uuid
		      AND av.safety_rules=$22
		      AND public.inbound_workflows_ready($11::uuid,$1::uuid)
 AND NOT EXISTS(SELECT 1 FROM policy_known_answer_phrases f JOIN messages source ON source.id=$11::uuid WHERE f.org_id=p.org_id AND f.policy_id=p.id AND f.normalized_phrase=public.normalize_known_phrase(source.body_text))
		      AND NOT EXISTS(SELECT 1 FROM messages sent WHERE sent.conversation_id=c.id AND sent.direction='outbound'
		          AND sent.delivery_status<>'failed' AND (sent.source_message_id=$11::uuid OR
		              (sent.source_message_id IS NULL AND sent.created_at>=(SELECT created_at FROM messages WHERE id=$11::uuid))))
		      AND EXISTS (
		          SELECT 1 FROM messages source
		          WHERE source.id=$11::uuid AND source.org_id=c.org_id AND source.conversation_id=c.id
		            AND source.direction='inbound'
		            AND source.id=(SELECT latest.id FROM messages latest WHERE latest.conversation_id=c.id AND latest.direction='inbound'
		                          ORDER BY latest.received_at DESC,latest.created_at DESC,latest.id DESC LIMIT 1)
		      )
		)
		INSERT INTO drafts(org_id,conversation_id,channel,status,subject,body_text,recipients,source,category,confidence,
		                   rationale,unanswered_questions,content_hash,source_message_id,knowledge_context,reply_intent,auto_reply_state,auto_request_id,policy_snapshot,grounding)
		SELECT $1::uuid,$2::uuid,$3,'proposed',$4,$5,'{}'::jsonb,'agent',NULLIF($6,''),$7,$8,$9::text[],$10,$11::uuid,$12::jsonb,$16,$17,NULLIF($18,'')::uuid,
		       jsonb_build_object('policy_id',$20::text,'agent_id',$21::text,'agent_version',$23::bigint,'response_mode',$13::text,'instructions',$14::text,'safety_rules',$22::text,'handoff_message',$15::text,'tool_evidence',$24::jsonb),$25::jsonb
		FROM valid_context
		ON CONFLICT(source_message_id) WHERE source_message_id IS NOT NULL DO NOTHING`,
			item.OrgID, item.ConversationID, item.Channel, item.Subject, body, proposal.Category,
			proposal.Confidence, proposal.Rationale, proposal.Unanswered, contentHash, item.MessageID, string(contextJSON),
			item.ResponseMode, item.AgentGuidance, item.HandoffMessage, intent, autoState, requestID, item.AccountID,
			item.HandlingPolicyID, item.AgentID, item.SafetyRules, item.AgentVersion, string(toolEvidenceJSON), string(groundingJSON))
		if execErr != nil {
			return fmt.Errorf("agents: insert draft: %w", execErr)
		}
		saved = result.RowsAffected() == 1
		if item.ClaimToken != "" {
			_, execErr = tx.Exec(ctx, `UPDATE assistant_draft_attempts SET claim_token=NULL,lease_expires_at=NULL
				WHERE source_message_id=$1::uuid AND claim_token=$2::uuid`, item.MessageID, item.ClaimToken)
			if execErr != nil {
				return execErr
			}
		}
		return nil
	})
	if err != nil {
		return false, err
	}
	return saved, nil
}

func nonNil[T any](values []T) []T {
	if values == nil {
		return []T{}
	}
	return values
}
