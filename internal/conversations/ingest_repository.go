package conversations

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

type ingestRepository struct{ q db.Querier }

func (r ingestRepository) findEmailThread(ctx context.Context, accountID, orgID string, references []string) (string, bool, error) {
	var thread string
	err := r.q.QueryRow(ctx, `SELECT COALESCE(c.provider_thread_id,refs.message_id) FROM unnest($3::text[]) WITH ORDINALITY refs(message_id,position) JOIN messages m ON m.account_id=$1::uuid AND m.org_id=$2::uuid AND m.internet_message_id=refs.message_id JOIN conversations c ON c.id=m.conversation_id ORDER BY refs.position LIMIT 1`, accountID, orgID, references).Scan(&thread)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	return thread, err == nil, err
}

func (r ingestRepository) createInboundConversation(ctx context.Context, in IngestInput, thread string, at time.Time) (string, error) {
	var id string
	err := r.q.QueryRow(ctx, `INSERT INTO conversations(org_id,account_id,channel,provider_thread_id,subject,status,last_message_at,first_inbound_at) VALUES($1::uuid,$2::uuid,$3,$4,$5,'open',$6,$6) ON CONFLICT(account_id,provider_thread_id) DO UPDATE SET updated_at=now() RETURNING id::text`, in.OrganizationID, in.AccountID, in.Channel, thread, in.Subject, at).Scan(&id)
	return id, err
}

func (r ingestRepository) insertInboundMessage(ctx context.Context, in IngestInput, conversationID string, headers []byte) (string, bool, error) {
	var id string
	var err error
	if in.Channel == "email" {
		references := in.References
		if references == nil {
			references = []string{}
		}
		err = r.q.QueryRow(ctx, `INSERT INTO messages(org_id,conversation_id,account_id,direction,channel,provider_message_id,internet_message_id,in_reply_to,thread_references,headers,from_addr,from_name,to_addrs,cc_addrs,subject,body_text,body_html,body_truncated,text_truncated_at,sent_at,received_at) VALUES($1::uuid,$2::uuid,$3::uuid,'inbound','email',$4,NULLIF($5,''),NULLIF($6,''),$7,$8::jsonb,$9::citext,$10,$11::citext[],$12::citext[],$13,$14,$15,$16,NULLIF($17,0),$18,$19) ON CONFLICT(account_id,provider_message_id) DO NOTHING RETURNING id::text`, in.OrganizationID, conversationID, in.AccountID, in.ProviderMessageID, in.InternetMessageID, in.InReplyTo, references, string(headers), in.FromAddress, in.FromName, in.To, in.Cc, in.Subject, in.Body, in.HTMLBody, in.BodyTruncated, in.TruncatedAt, in.SentAt, in.ReceivedAt).Scan(&id)
	} else if in.Channel == "website" {
		err = r.q.QueryRow(ctx, `INSERT INTO messages(org_id,conversation_id,account_id,direction,channel,provider_message_id,headers,from_addr,from_name,to_addrs,body_text,sent_at,received_at) VALUES($1::uuid,$2::uuid,$3::uuid,'inbound',$4,NULLIF($5,''),$6::jsonb,NULLIF($7,'')::citext,$8,$9::citext[],$10,$11,$11) ON CONFLICT(account_id,provider_message_id) DO NOTHING RETURNING id::text`, in.OrganizationID, conversationID, in.AccountID, in.Channel, in.ProviderMessageID, string(headers), in.FromAddress, in.FromName, in.To, in.Body, in.ReceivedAt).Scan(&id)
	} else {
		err = r.q.QueryRow(ctx, `INSERT INTO messages(org_id,conversation_id,account_id,direction,channel,provider_message_id,headers,from_addr,from_name,to_addrs,body_text,sent_at) VALUES($1::uuid,$2::uuid,$3::uuid,'inbound',$4,$5,$6::jsonb,NULLIF($7,'')::citext,$8,$9::citext[],$10,$11) ON CONFLICT(account_id,provider_message_id) DO NOTHING RETURNING id::text`, in.OrganizationID, conversationID, in.AccountID, in.Channel, in.ProviderMessageID, string(headers), in.FromAddress, in.FromName, in.To, in.Body, in.ReceivedAt).Scan(&id)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	return id, err == nil, err
}

func (r ingestRepository) isLiveInbound(ctx context.Context, messageID, orgID string) (bool, error) {
	var live bool
	err := r.q.QueryRow(ctx, `SELECT public.is_live_inbound($1::uuid,$2::uuid)`, messageID, orgID).Scan(&live)
	return live, err
}

func (r ingestRepository) resolveEmptyConversation(ctx context.Context, conversationID, orgID string, at time.Time) error {
	_, err := r.q.Exec(ctx, `UPDATE conversations SET status='resolved',resolved_at=$3 WHERE id=$1::uuid AND org_id=$2::uuid AND message_count=0 AND status='open'`, conversationID, orgID, at)
	return err
}

func (r ingestRepository) updateInboundCounts(ctx context.Context, conversationID string, at time.Time, unread bool, orgID string) error {
	_, err := r.q.Exec(ctx, `UPDATE conversations SET message_count=message_count+1,unread_count=unread_count+CASE WHEN $3 THEN 1 ELSE 0 END,last_message_at=GREATEST(COALESCE(last_message_at,$2),$2),first_inbound_at=LEAST(COALESCE(first_inbound_at,$2),$2) WHERE id=$1::uuid AND org_id=$4::uuid`, conversationID, at, unread, orgID)
	return err
}

func (r ingestRepository) insertAttachment(ctx context.Context, id, org, conversation, message, key, filename, contentType string, size int64, checksum string, inline bool, status, detail string) error {
	_, err := r.q.Exec(ctx, `INSERT INTO message_attachments(id,org_id,conversation_id,message_id,storage_key,filename,content_type,size_bytes,checksum_sha256,inline_display,status,failure_detail) VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,NULLIF($5,'')::uuid,$6,$7,$8,NULLIF($9,'')::text,$10,$11,NULLIF($12,''))`, id, org, conversation, message, key, filename, contentType, size, checksum, inline, status, detail)
	return err
}
