package website

import (
	"context"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

type messagesRepository struct{}

type websiteReplay struct {
	PayloadHash []byte
	MessageID   string
}

type websiteMessageRecord struct {
	Message WebsiteMessage
	Headers []byte
}

type websiteMessagePageInput struct {
	Scope    WebsiteSessionScope
	BeforeAt *time.Time
	BeforeID *string
	Limit    int
}

func (messagesRepository) FindReplay(ctx context.Context, q db.Querier, visitorID, requestID string) (websiteReplay, error) {
	var replay websiteReplay
	err := q.QueryRow(ctx, `SELECT payload_hash,message_id::text FROM website_message_requests WHERE visitor_id=$1::uuid AND client_request_id=$2::uuid`, visitorID, requestID).Scan(&replay.PayloadHash, &replay.MessageID)
	return replay, err
}

func (messagesRepository) LoadMessage(ctx context.Context, q db.Querier, id string, scope WebsiteSessionScope) (WebsiteMessage, error) {
	var message WebsiteMessage
	err := q.QueryRow(ctx, `SELECT id::text,direction,kind,body_text,COALESCE(delivery_status,''),sent_at FROM messages WHERE id=$1::uuid AND org_id=$2::uuid AND conversation_id=$3::uuid`, id, scope.OrganizationID, scope.ConversationID).Scan(&message.ID, &message.Direction, &message.Kind, &message.Body, &message.State, &message.CreatedAt)
	return message, err
}

func (messagesRepository) AccountAddress(ctx context.Context, q db.Querier, scope WebsiteSessionScope) (string, error) {
	var address string
	err := q.QueryRow(ctx, `SELECT from_address::text FROM channel_accounts WHERE id=$1::uuid AND org_id=$2::uuid`, scope.AccountID, scope.OrganizationID).Scan(&address)
	return address, err
}

func (messagesRepository) LockConversation(ctx context.Context, q db.Querier, scope WebsiteSessionScope) error {
	var id string
	return q.QueryRow(ctx, `SELECT id::text FROM conversations WHERE id=$1::uuid AND org_id=$2::uuid AND account_id=$3::uuid AND channel='website' FOR UPDATE`, scope.ConversationID, scope.OrganizationID, scope.AccountID).Scan(&id)
}

func (messagesRepository) RecordRequest(ctx context.Context, q db.Querier, scope WebsiteSessionScope, requestID string, payloadHash []byte, messageID string) error {
	_, err := q.Exec(ctx, `INSERT INTO website_message_requests(session_id,visitor_id,client_request_id,org_id,account_id,conversation_id,payload_hash,message_id)
			VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,$5::uuid,$6::uuid,$7,$8::uuid)`, scope.SessionID, scope.VisitorID, requestID, scope.OrganizationID, scope.AccountID, scope.ConversationID, payloadHash, messageID)
	return err
}

func (messagesRepository) ContactCaptureStatus(ctx context.Context, q db.Querier, visitorID string) (string, error) {
	var status string
	err := q.QueryRow(ctx, `SELECT contact_capture_status FROM website_visitors WHERE id=$1::uuid`, visitorID).Scan(&status)
	return status, err
}

func (messagesRepository) VisitorEmailState(ctx context.Context, q db.Querier, scope WebsiteSessionScope) (bool, bool, error) {
	var verified, optedIn bool
	err := q.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM conversations c JOIN customer_identities i ON i.org_id=c.org_id AND i.customer_id=c.customer_id WHERE c.id=$1::uuid AND c.org_id=$2::uuid AND i.kind='email' AND i.verified_by='verified_by_site'), EXISTS(SELECT 1 FROM conversations WHERE id=$1::uuid AND org_id=$2::uuid AND visitor_email_optin_at IS NOT NULL)`, scope.ConversationID, scope.OrganizationID).Scan(&verified, &optedIn)
	return verified, optedIn, err
}

func (messagesRepository) ListVisibleMessages(ctx context.Context, q db.Querier, in websiteMessagePageInput) ([]websiteMessageRecord, error) {
	rows, err := q.Query(ctx, `SELECT id::text,direction,kind,body_text,headers,COALESCE(delivery_status,''),sent_at
			FROM messages WHERE org_id=$1::uuid AND account_id=$2::uuid AND conversation_id=$3::uuid AND channel='website'
			  AND (direction='inbound' OR kind='contact_request' OR delivery_status IN ('submitted','accepted_by_provider','delivered','read'))
			  AND ($4::timestamptz IS NULL OR (sent_at,id)<($4::timestamptz,$5::uuid))
			ORDER BY sent_at DESC,id DESC LIMIT $6`, in.Scope.OrganizationID, in.Scope.AccountID, in.Scope.ConversationID, in.BeforeAt, in.BeforeID, in.Limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]websiteMessageRecord, 0)
	for rows.Next() {
		var item websiteMessageRecord
		if err := rows.Scan(&item.Message.ID, &item.Message.Direction, &item.Message.Kind, &item.Message.Body, &item.Headers, &item.Message.State, &item.Message.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}
