package delivery

import (
	"context"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

type outcomeRepository struct{}

type replyOutcomeRecord struct{ DraftID, SourceMessageID, InternetMessageID, Channel string }

func (outcomeRepository) recordTeammateReply(ctx context.Context, tx db.Querier, orgID, conversationID, actorID, messageID string) error {
	if _, err := tx.Exec(ctx, `UPDATE conversations SET human_takeover=true WHERE org_id=$1::uuid AND id=$2::uuid`, orgID, conversationID); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO conversation_activity_events(org_id,conversation_id,actor_user_id,kind,details) VALUES($1::uuid,$2::uuid,$3::uuid,'teammate_replied',jsonb_build_object('message_id',$4::text)) ON CONFLICT DO NOTHING`, orgID, conversationID, actorID, messageID)
	return err
}

func (outcomeRepository) reconciliationStatus(ctx context.Context, tx db.Querier, orgID, messageID string) (string, error) {
	var status string
	err := tx.QueryRow(ctx, `SELECT m.delivery_status FROM messages m JOIN conversations c ON c.id=m.conversation_id AND c.org_id=m.org_id WHERE m.id=$1::uuid AND m.org_id=$2::uuid AND m.direction='outbound' FOR UPDATE OF m`, messageID, orgID).Scan(&status)
	return status, err
}
func (outcomeRepository) resolveMessage(ctx context.Context, tx db.Querier, orgID, messageID, status string) error {
	_, err := tx.Exec(ctx, `UPDATE messages SET delivery_status=$2,reconcile_required=false,delivery_checked_at=now() WHERE id=$1::uuid AND org_id=$3::uuid AND reconcile_required`, messageID, status, orgID)
	return err
}
func (outcomeRepository) recordReconciliation(ctx context.Context, tx db.Querier, orgID, messageID, actorID, status, reason string) error {
	_, err := tx.Exec(ctx, `INSERT INTO delivery_reconciliation_events(org_id,message_id,actor_user_id,previous_status,resolved_status,reason) VALUES($1::uuid,$2::uuid,NULLIF($3,'')::uuid,'unknown',$4,$5)`, orgID, messageID, actorID, status, reason)
	return err
}
func (outcomeRepository) lockConversation(ctx context.Context, tx db.Querier, conversationID, orgID string) error {
	var id string
	return tx.QueryRow(ctx, `SELECT id FROM conversations WHERE id=$1::uuid AND org_id=$2::uuid FOR UPDATE`, conversationID, orgID).Scan(&id)
}
func (outcomeRepository) replyOutcome(ctx context.Context, tx db.Querier, messageID, orgID, conversationID string) (replyOutcomeRecord, error) {
	var out replyOutcomeRecord
	err := tx.QueryRow(ctx, `SELECT COALESCE(source_draft_id::text,''),COALESCE(source_message_id::text,''),COALESCE(internet_message_id,''),channel FROM messages WHERE id=$1::uuid AND org_id=$2::uuid AND conversation_id=$3::uuid`, messageID, orgID, conversationID).Scan(&out.DraftID, &out.SourceMessageID, &out.InternetMessageID, &out.Channel)
	return out, err
}
func (outcomeRepository) lockDraftState(ctx context.Context, tx db.Querier, draftID, orgID, conversationID string) (string, error) {
	var state string
	err := tx.QueryRow(ctx, `SELECT auto_reply_state FROM drafts WHERE id=$1::uuid AND org_id=$2::uuid AND conversation_id=$3::uuid FOR UPDATE`, draftID, orgID, conversationID).Scan(&state)
	return state, err
}
func (outcomeRepository) finishMessage(ctx context.Context, tx db.Querier, messageID, orgID, providerID, state, detail, conversationID string) (int64, error) {
	tag, err := tx.Exec(ctx, `UPDATE messages SET provider_message_id=NULLIF($3,''),delivery_status=$4,delivery_detail=NULLIF($5,''),reconcile_required=$6,sent_at=now() WHERE id=$1::uuid AND org_id=$2::uuid AND conversation_id=$7::uuid AND delivery_status='queued'`, messageID, orgID, providerID, state, detail, state == "unknown", conversationID)
	return tag.RowsAffected(), err
}
func (outcomeRepository) restoreAutomaticDraft(ctx context.Context, tx db.Querier, draftID, detail string) (int64, error) {
	tag, err := tx.Exec(ctx, `UPDATE drafts SET auto_reply_state='failed',status='proposed',sent_message_id=NULL,rejection_reason=NULLIF($2,'') WHERE id=$1::uuid AND auto_reply_state='sending'`, draftID, detail)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}
func (outcomeRepository) restoreManualDraft(ctx context.Context, tx db.Querier, draftID, detail, messageID string) (int64, error) {
	tag, err := tx.Exec(ctx, `UPDATE drafts SET status='edited',sent_message_id=NULL,rejection_reason=NULLIF($2,'') WHERE id=$1::uuid AND status='approved' AND sent_message_id=$3::uuid`, draftID, detail, messageID)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}
func (outcomeRepository) releaseAttachments(ctx context.Context, tx db.Querier, messageID string) error {
	_, err := tx.Exec(ctx, `UPDATE message_attachments SET message_id=NULL,status='staged',expires_at=now()+interval '24 hours' WHERE message_id=$1::uuid AND status='stored'`, messageID)
	return err
}
func (outcomeRepository) markUnknownAutomatic(ctx context.Context, tx db.Querier, draftID, messageID string) (int64, error) {
	tag, err := tx.Exec(ctx, `UPDATE drafts SET auto_reply_state='unknown',status='cancelled',rejection_reason='delivery state unknown; reconcile before retry',sent_message_id=$2::uuid WHERE id=$1::uuid AND auto_reply_state='sending' AND sent_message_id=$2::uuid`, draftID, messageID)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}
func (outcomeRepository) markUnknownManual(ctx context.Context, tx db.Querier, draftID, messageID string) (int64, error) {
	tag, err := tx.Exec(ctx, `UPDATE drafts SET status='cancelled',rejection_reason='delivery state unknown; reconcile before retry',sent_message_id=$2::uuid WHERE id=$1::uuid AND status='approved' AND sent_message_id=$2::uuid`, draftID, messageID)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}
func (outcomeRepository) markSentAutomatic(ctx context.Context, tx db.Querier, draftID, messageID string) (int64, error) {
	tag, err := tx.Exec(ctx, `UPDATE drafts SET auto_reply_state='sent',status='sent',sent_message_id=$2::uuid WHERE id=$1::uuid AND auto_reply_state='sending' AND sent_message_id=$2::uuid`, draftID, messageID)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}
func (outcomeRepository) markSentManual(ctx context.Context, tx db.Querier, draftID, messageID string) (int64, error) {
	tag, err := tx.Exec(ctx, `UPDATE drafts SET status='sent',sent_message_id=$2::uuid WHERE id=$1::uuid AND status='approved' AND sent_message_id=$2::uuid`, draftID, messageID)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}
func (outcomeRepository) latestInbound(ctx context.Context, tx db.Querier, conversationID, orgID string) (string, error) {
	var id string
	err := tx.QueryRow(ctx, `SELECT id::text FROM messages WHERE conversation_id=$1::uuid AND org_id=$2::uuid AND direction='inbound' ORDER BY received_at DESC,created_at DESC,id DESC LIMIT 1`, conversationID, orgID).Scan(&id)
	return id, err
}
func (outcomeRepository) incrementConversation(ctx context.Context, tx db.Querier, conversationID, orgID string, clear bool) error {
	_, err := tx.Exec(ctx, `UPDATE conversations SET message_count=message_count+1,last_message_at=GREATEST(COALESCE(last_message_at,now()),now()),unread_count=CASE WHEN $3 THEN 0 ELSE unread_count END WHERE id=$1::uuid AND org_id=$2::uuid`, conversationID, orgID, clear)
	return err
}
func (outcomeRepository) setWaitingCustomer(ctx context.Context, tx db.Querier, conversationID, orgID string) error {
	_, err := tx.Exec(ctx, `UPDATE conversations SET status='waiting_customer' WHERE id=$1::uuid AND org_id=$2::uuid AND status='open'`, conversationID, orgID)
	return err
}
