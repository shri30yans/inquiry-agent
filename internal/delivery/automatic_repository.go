package delivery

import (
	"context"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

type automaticRepository struct{}

type automaticReplyRecord struct {
	DraftID, OrganizationID, ConversationID, SourceMessageID, RequestID                 string
	AccountID, Channel, Provider, Address, AccountSettings, OutboxStatus                string
	Contact, ContactName, Subject, Body, ThreadID, ProviderMessageID, InternetMessageID string
	References                                                                          []string
	Intent, Source, DisplayName, AccountReplyTo, AccountBCC, ListID                     string
}
type knowledgeFact struct {
	ID      string `json:"id"`
	Version int    `json:"version"`
	Body    string `json:"body"`
}

func (automaticRepository) queuedIDs(ctx context.Context, q db.Querier, limit int) ([]string, error) {
	rows, err := q.Query(ctx, `SELECT id::text FROM drafts WHERE auto_reply_state='queued' ORDER BY created_at,id LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]string, 0, limit)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
func (automaticRepository) draftOwner(ctx context.Context, tx db.Querier, draftID string) (string, string, error) {
	var orgID, conversationID string
	err := tx.QueryRow(ctx, `SELECT org_id::text,conversation_id::text FROM drafts WHERE id=$1::uuid`, draftID).Scan(&orgID, &conversationID)
	return orgID, conversationID, err
}
func (automaticRepository) existingReply(ctx context.Context, tx db.Querier, orgID, conversationID, sourceID string) (bool, error) {
	var exists bool
	err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM messages WHERE org_id=$1::uuid AND conversation_id=$2::uuid AND source_message_id=$3::uuid AND direction='outbound' AND delivery_status IN ('queued','submitted','accepted_by_provider','delivered','read','unknown'))`, orgID, conversationID, sourceID).Scan(&exists)
	return exists, err
}
func (automaticRepository) cancelExistingReply(ctx context.Context, tx db.Querier, draftID, orgID string) error {
	_, err := tx.Exec(ctx, `UPDATE drafts SET status='cancelled',auto_reply_state='skipped',rejection_reason='superseded by an existing reply' WHERE id=$1::uuid AND org_id=$2::uuid AND auto_reply_state='queued'`, draftID, orgID)
	return err
}
func (automaticRepository) pendingReply(ctx context.Context, tx db.Querier, draftID, sourceID string) (automaticReplyRecord, []byte, error) {
	var item automaticReplyRecord
	var knowledge []byte
	err := tx.QueryRow(ctx, `SELECT d.id::text,d.org_id::text,d.conversation_id::text,d.source_message_id::text,COALESCE(d.auto_request_id::text,''),d.reply_intent,d.channel,c.account_id::text,a.provider,a.from_address::text,COALESCE(a.display_name,''),COALESCE(a.reply_to::text,''),COALESCE(a.bcc_address::text,''),a.settings,a.outbox_status,COALESCE(NULLIF(m.headers->>'Reply-To',''),m.from_addr::text,''),COALESCE(m.from_name,''),COALESCE(m.headers->>'List-Id',''),c.subject,d.body_text,COALESCE(c.provider_thread_id,''),COALESCE(m.provider_message_id,''),COALESCE(m.internet_message_id,''),m.thread_references,d.knowledge_context,d.source FROM drafts d JOIN conversations c ON c.id=d.conversation_id AND c.org_id=d.org_id JOIN channel_accounts a ON a.id=c.account_id AND a.org_id=c.org_id AND a.status='active' JOIN channel_policy_assignments assignment ON assignment.channel_account_id=a.id AND assignment.org_id=a.org_id AND assignment.is_default JOIN handling_policies p ON p.org_id=a.org_id AND p.id=assignment.handling_policy_id JOIN messages m ON m.id=d.source_message_id AND m.org_id=d.org_id AND m.conversation_id=c.id AND m.direction='inbound' WHERE d.id=$1::uuid AND d.source_message_id=$2::uuid AND d.status='proposed' AND d.auto_reply_state='queued'`, draftID, sourceID).Scan(&item.DraftID, &item.OrganizationID, &item.ConversationID, &item.SourceMessageID, &item.RequestID, &item.Intent, &item.Channel, &item.AccountID, &item.Provider, &item.Address, &item.DisplayName, &item.AccountReplyTo, &item.AccountBCC, &item.AccountSettings, &item.OutboxStatus, &item.Contact, &item.ContactName, &item.ListID, &item.Subject, &item.Body, &item.ThreadID, &item.ProviderMessageID, &item.InternetMessageID, &item.References, &knowledge, &item.Source)
	return item, knowledge, err
}
func (automaticRepository) markSkipped(ctx context.Context, tx db.Querier, draftID, newStatus string) error {
	_, err := tx.Exec(ctx, `UPDATE drafts SET auto_reply_state='skipped',status=$2 WHERE id=$1::uuid AND auto_reply_state='queued'`, draftID, newStatus)
	return err
}
func (automaticRepository) updateDraftReason(ctx context.Context, tx db.Querier, draftID, reason string) error {
	_, err := tx.Exec(ctx, `UPDATE drafts SET auto_reply_state='skipped',status='proposed',rejection_reason=$2 WHERE id=$1::uuid AND auto_reply_state='queued'`, draftID, reason)
	return err
}
func (automaticRepository) markReservationUnknown(ctx context.Context, tx db.Querier, draftID string) error {
	_, err := tx.Exec(ctx, `UPDATE drafts SET auto_reply_state='unknown',status='cancelled',rejection_reason='automatic send reservation already exists; reconcile before retry' WHERE id=$1::uuid AND auto_reply_state='queued'`, draftID)
	return err
}
func (automaticRepository) credentials(ctx context.Context, q db.Querier, accountID string) (map[string]string, error) {
	rows, err := q.Query(ctx, `SELECT credential_key,secret_ciphertext FROM channel_credentials WHERE account_id=$1::uuid`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			return nil, err
		}
		out[key] = value
	}
	return out, rows.Err()
}
func (automaticRepository) knowledge(ctx context.Context, tx db.Querier, orgID string, ids []string) ([]knowledgeFact, error) {
	rows, err := tx.Query(ctx, `SELECT id::text,version,body FROM knowledge_items WHERE org_id=$1::uuid AND id=ANY($2::uuid[]) AND status='published' AND (expires_at IS NULL OR expires_at>now()) ORDER BY id FOR SHARE`, orgID, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []knowledgeFact
	for rows.Next() {
		var f knowledgeFact
		if err := rows.Scan(&f.ID, &f.Version, &f.Body); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}
