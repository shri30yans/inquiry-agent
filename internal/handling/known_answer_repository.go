package handling

import (
	"context"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

type KnownAnswerScope struct {
	OrganizationID string
	ConversationID string
}

type KnownAnswerCandidate struct {
	Org          string
	Conversation string
	Message      string
}

type ExactAnswerInput struct {
	Scope     KnownAnswerScope
	MessageID string
	PolicyID  string
}

type ExactAnswer struct {
	Reply    string
	Mode     string
	Snapshot string
}

type KnownAnswerDraftInput struct {
	Scope          KnownAnswerScope
	MessageID      string
	Reply          string
	ContentHash    string
	AutoReplyState string
	AutoRequestID  string
	PolicySnapshot string
}

type KnownAnswerRepository struct{}

func (KnownAnswerRepository) ListCandidates(ctx context.Context, q db.Querier, limit int) ([]KnownAnswerCandidate, error) {
	rows, err := q.Query(ctx, `SELECT c.org_id::text,c.id::text,m.id::text
 FROM messages m JOIN conversations c ON c.id=m.conversation_id AND c.org_id=m.org_id
 JOIN organizations o ON o.id=c.org_id AND o.status='active'
 JOIN channel_accounts ca ON ca.id=c.account_id AND ca.org_id=c.org_id AND ca.status='active'
 JOIN channel_policy_assignments a ON a.channel_account_id=ca.id AND a.org_id=ca.org_id AND a.is_default
 JOIN handling_policies p ON p.id=a.handling_policy_id AND p.org_id=a.org_id AND p.response_mode<>'human'
 JOIN policy_known_answer_phrases f ON f.org_id=p.org_id AND f.policy_id=p.id AND f.normalized_phrase=public.normalize_known_phrase(m.body_text)
 WHERE m.direction='inbound' AND c.status='open' AND NOT c.human_takeover
 AND public.inbound_workflows_ready(m.id,m.org_id)
 AND NOT EXISTS(SELECT 1 FROM drafts d WHERE d.source_message_id=m.id)
 AND m.id=(SELECT latest.id FROM messages latest WHERE latest.conversation_id=c.id AND latest.direction='inbound' ORDER BY received_at DESC,created_at DESC,id DESC LIMIT 1)
 AND NOT EXISTS(SELECT 1 FROM messages sent WHERE sent.conversation_id=c.id AND sent.direction='outbound' AND sent.delivery_status<>'failed'
   AND (sent.source_message_id=m.id OR (sent.source_message_id IS NULL AND sent.created_at>=m.created_at)))
 ORDER BY m.received_at,m.id LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]KnownAnswerCandidate, 0)
	for rows.Next() {
		var item KnownAnswerCandidate
		if err := rows.Scan(&item.Org, &item.Conversation, &item.Message); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

func (KnownAnswerRepository) LockCurrentPolicy(ctx context.Context, q db.Querier, scope KnownAnswerScope) (string, error) {
	var id string
	err := q.QueryRow(ctx, `SELECT p.id::text FROM conversations c
     JOIN channel_policy_assignments a ON a.channel_account_id=c.account_id AND a.org_id=c.org_id AND a.is_default
     JOIN handling_policies p ON p.id=a.handling_policy_id AND p.org_id=a.org_id
     WHERE c.id=$1::uuid AND c.org_id=$2::uuid FOR SHARE OF a,p`, scope.ConversationID, scope.OrganizationID).Scan(&id)
	return id, err
}

func (KnownAnswerRepository) FindExactAnswer(ctx context.Context, q db.Querier, in ExactAnswerInput) (ExactAnswer, error) {
	var answer ExactAnswer
	err := q.QueryRow(ctx, `SELECT k.reply,p.response_mode,jsonb_build_object('kind','known_answer','policy_id',p.id::text,
     'response_mode',p.response_mode,'answer_id',k.id::text,'reply',k.reply,'phrase',f.normalized_phrase)::text
     FROM conversations c JOIN channel_accounts ca ON ca.id=c.account_id AND ca.org_id=c.org_id AND ca.status='active'
     JOIN handling_policies p ON p.id=$4::uuid AND p.org_id=c.org_id
     JOIN policy_known_answer_phrases f ON f.policy_id=p.id AND f.org_id=p.org_id
     JOIN policy_known_answers k ON k.id=f.answer_id AND k.org_id=f.org_id AND k.policy_id=f.policy_id
     JOIN messages m ON m.id=$3::uuid AND m.conversation_id=c.id AND m.org_id=c.org_id
     WHERE c.id=$1::uuid AND c.org_id=$2::uuid AND c.status='open' AND NOT c.human_takeover AND p.response_mode<>'human'
     AND f.normalized_phrase=public.normalize_known_phrase(m.body_text)
     AND public.inbound_workflows_ready(m.id,m.org_id)
     AND NOT EXISTS(SELECT 1 FROM messages sent WHERE sent.conversation_id=c.id AND sent.direction='outbound' AND sent.delivery_status<>'failed'
       AND (sent.source_message_id=m.id OR (sent.source_message_id IS NULL AND sent.created_at>=m.created_at)))`, in.Scope.ConversationID, in.Scope.OrganizationID, in.MessageID, in.PolicyID).Scan(&answer.Reply, &answer.Mode, &answer.Snapshot)
	return answer, err
}

func (KnownAnswerRepository) InsertDraft(ctx context.Context, q db.Querier, in KnownAnswerDraftInput) (bool, error) {
	result, err := q.Exec(ctx, `INSERT INTO drafts(org_id,conversation_id,channel,subject,body_text,source,content_hash,source_message_id,
     reply_intent,auto_reply_state,auto_request_id,policy_snapshot,rationale)
     SELECT c.org_id,c.id,c.channel,c.subject,$4,'known_answer',$5,$3::uuid,'answer',$6,NULLIF($7,'')::uuid,$8::jsonb,
       'Exact match to a fixed answer approved in the channel response policy. No AI model was called.'
     FROM conversations c WHERE c.id=$1::uuid AND c.org_id=$2::uuid
     ON CONFLICT(source_message_id) WHERE source_message_id IS NOT NULL DO NOTHING`, in.Scope.ConversationID, in.Scope.OrganizationID, in.MessageID, in.Reply, in.ContentHash, in.AutoReplyState, in.AutoRequestID, in.PolicySnapshot)
	if err != nil {
		return false, err
	}
	return result.RowsAffected() == 1, nil
}
