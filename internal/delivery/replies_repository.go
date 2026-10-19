package delivery

import (
	"context"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

type replyRepository struct{}

func (replyRepository) insertIntent(ctx context.Context, tx db.Querier, args replyIntentRecord) (string, error) {
	var id string
	err := tx.QueryRow(ctx, `INSERT INTO messages(
		org_id,conversation_id,account_id,direction,channel,from_addr,from_name,to_addrs,cc_addrs,
		subject,body_text,template_name,ai_generated,delivery_status,reconcile_required,sent_at,
		client_request_id,send_intent_hash,source_draft_id,source_message_id,internet_message_id,
		in_reply_to,thread_references,headers)
		VALUES($1::uuid,$2::uuid,$3::uuid,'outbound',$4,NULLIF($5,'')::citext,$6,$7::citext[],$8::citext[],
		$9,$10,NULLIF($11,''),$12,'queued',false,now(),$13::uuid,$14,$15::uuid,$16::uuid,NULLIF($17,''),
		NULLIF($18,''),$19::text[],$20::jsonb)
		ON CONFLICT (org_id,client_request_id) WHERE client_request_id IS NOT NULL DO NOTHING
		RETURNING id::text`, args.OrganizationID, args.ConversationID, args.AccountID, args.Channel,
		args.FromAddress, args.FromName, args.To, args.CC, args.Subject, args.Body,
		args.TemplateName, args.AIGenerated, args.ClientRequestID, args.IntentHash, args.SourceDraftID,
		args.SourceMessageID, args.InternetMessageID, args.InReplyTo, args.References, args.Headers).Scan(&id)
	return id, err
}

type replyIntentRecord struct {
	OrganizationID, ConversationID, AccountID, Channel string
	FromAddress, FromName                              string
	To, CC                                             []string
	Subject, Body, TemplateName                        string
	AIGenerated                                        bool
	ClientRequestID                                    string
	IntentHash                                         []byte
	SourceDraftID, SourceMessageID                     any
	InternetMessageID, InReplyTo                       string
	References                                         []string
	Headers                                            []byte
}

func (replyRepository) existsActiveOutbound(ctx context.Context, tx db.Querier, orgID, conversationID, sourceMessageID string) (bool, error) {
	var exists bool
	err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM messages WHERE org_id=$1::uuid AND conversation_id=$2::uuid AND source_message_id=$3::uuid AND direction='outbound' AND (delivery_status IN ('queued','unknown') OR (channel<>'website' AND delivery_status='submitted')))`, orgID, conversationID, sourceMessageID).Scan(&exists)
	return exists, err
}

func (replyRepository) draftSource(ctx context.Context, tx db.Querier, in ReplyReservation) (string, error) {
	var source string
	err := tx.QueryRow(ctx, `SELECT source FROM drafts WHERE id=$1::uuid AND org_id=$2::uuid AND conversation_id=$3::uuid`, in.DraftID, in.OrganizationID, in.ConversationID).Scan(&source)
	return source, err
}

func (replyRepository) existingIntent(ctx context.Context, tx db.Querier, orgID, requestID string) (replyIntentSnapshot, error) {
	var out replyIntentSnapshot
	err := tx.QueryRow(ctx, `SELECT id::text,conversation_id::text,account_id::text,channel,COALESCE(source_message_id::text,''),delivery_status,send_intent_hash,headers FROM messages WHERE org_id=$1::uuid AND client_request_id=$2::uuid`, orgID, requestID).Scan(&out.MessageID, &out.ConversationID, &out.AccountID, &out.Channel, &out.SourceMessageID, &out.State, &out.Hash, &out.Headers)
	return out, err
}

type replyIntentSnapshot struct {
	MessageID, ConversationID, AccountID, Channel, SourceMessageID, State string
	Hash, Headers                                                         []byte
}

func (replyRepository) lockConversation(ctx context.Context, tx db.Querier, conversationID, orgID string) error {
	var id string
	return tx.QueryRow(ctx, `SELECT id::text FROM conversations WHERE id=$1::uuid AND org_id=$2::uuid FOR UPDATE`, conversationID, orgID).Scan(&id)
}

func (replyRepository) lockDraft(ctx context.Context, tx db.Querier, draftID, orgID, conversationID string) (lockedDraft, error) {
	var d lockedDraft
	err := tx.QueryRow(ctx, `SELECT status,auto_reply_state,channel,COALESCE(source_message_id::text,''),body_text,COALESCE(auto_request_id::text,''),source FROM drafts WHERE id=$1::uuid AND org_id=$2::uuid AND conversation_id=$3::uuid FOR UPDATE`, draftID, orgID, conversationID).Scan(&d.status, &d.autoState, &d.channel, &d.sourceMessageID, &d.body, &d.autoRequestID, &d.source)
	return d, err
}

func (replyRepository) organizationStatus(ctx context.Context, tx db.Querier, orgID string) (string, error) {
	var status string
	err := tx.QueryRow(ctx, `SELECT status FROM organizations WHERE id=$1::uuid FOR SHARE`, orgID).Scan(&status)
	return status, err
}

func (replyRepository) latestInbound(ctx context.Context, tx db.Querier, conversationID, orgID string) (string, error) {
	var id string
	err := tx.QueryRow(ctx, `SELECT id::text FROM messages WHERE conversation_id=$1::uuid AND org_id=$2::uuid AND direction='inbound' ORDER BY received_at DESC,created_at DESC,id DESC LIMIT 1`, conversationID, orgID).Scan(&id)
	return id, err
}

func (replyRepository) claimAutomaticDraft(ctx context.Context, tx db.Querier, in ReplyReservation, messageID string, bodyHash string) (int64, error) {
	tag, err := tx.Exec(ctx, `UPDATE drafts SET auto_reply_state='sending',sent_message_id=$2::uuid,body_text=$3,content_hash=$4 WHERE id=$1::uuid AND org_id=$5::uuid AND conversation_id=$6::uuid AND status='proposed' AND auto_reply_state='queued'`, in.DraftID, messageID, in.Body, bodyHash, in.OrganizationID, in.ConversationID)
	return tag.RowsAffected(), err
}

func (replyRepository) approveDraft(ctx context.Context, tx db.Querier, in ReplyReservation, messageID, source, autoState, bodyHash string) (int64, error) {
	tag, err := tx.Exec(ctx, `UPDATE drafts SET status='approved',source=$3,body_text=$4,content_hash=$5,reviewed_by=NULLIF($6,'')::uuid,reviewed_at=now(),sent_message_id=$2::uuid,auto_reply_state=$7 WHERE id=$1::uuid AND org_id=$8::uuid AND conversation_id=$9::uuid AND status IN ('proposed','edited') AND auto_reply_state NOT IN ('sending','sent','unknown')`, in.DraftID, messageID, source, in.Body, bodyHash, in.ReviewerID, autoState, in.OrganizationID, in.ConversationID)
	return tag.RowsAffected(), err
}

func (replyRepository) cancelQueuedDrafts(ctx context.Context, tx db.Querier, in ReplyReservation) error {
	_, err := tx.Exec(ctx, `UPDATE drafts SET status='cancelled',auto_reply_state='skipped',rejection_reason='superseded by a manual reply' WHERE org_id=$1::uuid AND conversation_id=$2::uuid AND source_message_id=$3::uuid AND auto_reply_state='queued' AND ($4::text='' OR id<>NULLIF($4::text,'')::uuid)`, in.OrganizationID, in.ConversationID, in.SourceMessageID, in.DraftID)
	return err
}

func (replyRepository) linkReservedAttachments(ctx context.Context, tx db.Querier, ids []string, orgID, conversationID, messageID string, stagedOnly bool) (int64, error) {
	query := `UPDATE message_attachments SET message_id=$4::uuid,status='stored',expires_at=NULL WHERE id=ANY($1::uuid[]) AND org_id=$2::uuid AND conversation_id=$3::uuid AND message_id IS NULL AND status IN ('staged','sending') AND expires_at>now()`
	if stagedOnly {
		query = `UPDATE message_attachments SET message_id=$4::uuid,status='stored',expires_at=NULL WHERE id=ANY($1::uuid[]) AND org_id=$2::uuid AND conversation_id=$3::uuid AND message_id IS NULL AND status='sending' AND expires_at>now()`
	}
	tag, err := tx.Exec(ctx, query, ids, orgID, conversationID, messageID)
	return tag.RowsAffected(), err
}

func (replyRepository) messageState(ctx context.Context, tx db.Querier, messageID, orgID, conversationID string) (string, error) {
	var state string
	err := tx.QueryRow(ctx, `SELECT delivery_status FROM messages WHERE id=$1::uuid AND org_id=$2::uuid AND conversation_id=$3::uuid`, messageID, orgID, conversationID).Scan(&state)
	return state, err
}

func (replyRepository) draftConversation(ctx context.Context, tx db.Querier, draftID, orgID string) (string, error) {
	var id string
	err := tx.QueryRow(ctx, `SELECT conversation_id::text FROM drafts WHERE id=$1::uuid AND org_id=$2::uuid`, draftID, orgID).Scan(&id)
	return id, err
}

func (replyRepository) rejectDraft(ctx context.Context, tx db.Querier, draftID, orgID, autoState, reason, reviewerID string) (int64, error) {
	tag, err := tx.Exec(ctx, `UPDATE drafts SET status='rejected',auto_reply_state=$3,rejection_reason=$4,reviewed_by=$5::uuid,reviewed_at=now() WHERE id=$1::uuid AND org_id=$2::uuid AND status IN ('proposed','edited') AND auto_reply_state<>'sending'`, draftID, orgID, autoState, reason, reviewerID)
	return tag.RowsAffected(), err
}

func (replyRepository) whatsappTemplate(ctx context.Context, q db.Querier, orgID, accountID, templateID string) (WhatsAppTemplate, error) {
	var t WhatsAppTemplate
	err := q.QueryRow(ctx, `SELECT t.id::text,t.account_id::text,a.display_name,a.from_address::text,t.label,t.provider_template_name,t.language,t.body_parameter_count FROM message_templates t JOIN channel_accounts a ON a.id=t.account_id WHERE t.id=$1::uuid AND t.org_id=$2::uuid AND t.account_id=$3::uuid AND a.channel='whatsapp'`, templateID, orgID, accountID).Scan(&t.ID, &t.AccountID, &t.AccountName, &t.AccountAddress, &t.Label, &t.ProviderTemplateName, &t.Language, &t.BodyParameterCount)
	return t, err
}

func (replyRepository) outboxStatus(ctx context.Context, q db.Querier, accountID, orgID string) (string, error) {
	var status string
	err := q.QueryRow(ctx, `SELECT outbox_status FROM channel_accounts WHERE id=$1::uuid AND org_id=$2::uuid AND channel='email'`, accountID, orgID).Scan(&status)
	return status, err
}

func (replyRepository) target(ctx context.Context, q db.Querier, orgID, conversationID string) (ReplyTarget, error) {
	var t ReplyTarget
	err := q.QueryRow(ctx, `SELECT c.account_id::text,c.channel,a.provider,a.from_address::text,COALESCE(a.display_name,''),COALESCE(a.reply_to::text,''),COALESCE(a.bcc_address::text,''),c.subject,COALESCE(c.provider_thread_id,''),COALESCE(NULLIF(m.headers->>'Reply-To',''),m.from_addr::text,m.to_addrs[1]::text,''),COALESCE(m.from_name,''),COALESCE(m.headers->>'List-Id',''),COALESCE(m.id::text,''),m.provider_message_id,m.internet_message_id,m.sent_at,m.thread_references,a.settings FROM conversations c JOIN channel_accounts a ON a.id=c.account_id LEFT JOIN LATERAL(SELECT id,headers,from_addr,to_addrs,from_name,provider_message_id,internet_message_id,sent_at,received_at,thread_references FROM messages WHERE conversation_id=c.id AND direction='inbound' ORDER BY received_at DESC,created_at DESC,id DESC LIMIT 1)m ON true WHERE c.id=$1::uuid AND c.org_id=$2::uuid AND a.status='active'`, conversationID, orgID).Scan(&t.AccountID, &t.Channel, &t.Provider, &t.Address, &t.DisplayName, &t.AccountReplyTo, &t.AccountBCC, &t.ConversationSubject, &t.ThreadID, &t.Contact, &t.ContactName, &t.ListID, &t.SourceMessageID, &t.ProviderMessageID, &t.InternetMessageID, &t.LastInboundAt, &t.References, &t.Settings)
	return t, err
}

func (replyRepository) draftAvailable(ctx context.Context, q db.Querier, orgID, conversationID, draftID string) (bool, error) {
	var available bool
	err := q.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM drafts WHERE id=$1::uuid AND org_id=$2::uuid AND conversation_id=$3::uuid AND status IN ('proposed','edited') AND auto_reply_state NOT IN ('sending','sent','unknown'))`, draftID, orgID, conversationID).Scan(&available)
	return available, err
}

func (replyRepository) findMessage(ctx context.Context, q db.Querier, orgID, requestID string) (RecordedReply, error) {
	var reply RecordedReply
	err := q.QueryRow(ctx, `SELECT conversation_id::text,delivery_status FROM messages WHERE org_id=$1::uuid AND client_request_id=$2::uuid`, orgID, requestID).Scan(&reply.ConversationID, &reply.State)
	return reply, err
}
