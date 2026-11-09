package website

import (
	"context"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

type emailRepository struct{}

type visitorEmailOptIn struct {
	OptedAt *time.Time
	Email   *string
}

type visitorTranscriptMessage struct {
	Direction string
	Body      string
}

type optedInReply struct {
	Recipient string
	Body      string
	LastSeen  time.Time
}

func (emailRepository) OptedInEmail(ctx context.Context, q db.Querier, scope WebsiteSessionScope) (*string, error) {
	var email *string
	err := q.QueryRow(ctx, `SELECT visitor_email_optin_email FROM conversations WHERE id=$1::uuid AND org_id=$2::uuid`, scope.ConversationID, scope.OrganizationID).Scan(&email)
	return email, err
}

func (emailRepository) LockEmailOptIn(ctx context.Context, q db.Querier, scope WebsiteSessionScope) (visitorEmailOptIn, error) {
	var optIn visitorEmailOptIn
	err := q.QueryRow(ctx, `SELECT visitor_email_optin_at,visitor_email_optin_email
			FROM conversations WHERE id=$1::uuid AND org_id=$2::uuid AND account_id=$3::uuid FOR UPDATE`, scope.ConversationID, scope.OrganizationID, scope.AccountID).Scan(&optIn.OptedAt, &optIn.Email)
	return optIn, err
}

func (emailRepository) UpdateVisitorLastSeen(ctx context.Context, q db.Querier, visitorID string, at time.Time) error {
	_, err := q.Exec(ctx, `UPDATE website_visitors SET last_seen_at=$2 WHERE id=$1::uuid AND revoked_at IS NULL`, visitorID, at)
	return err
}

func (emailRepository) SaveEmailOptIn(ctx context.Context, q db.Querier, scope WebsiteSessionScope, email string, at time.Time) error {
	_, err := q.Exec(ctx, `UPDATE conversations SET visitor_email_optin_at=$2,visitor_email_optin_email=$3 WHERE id=$1::uuid AND org_id=$4::uuid AND visitor_email_optin_at IS NULL`, scope.ConversationID, at, email, scope.OrganizationID)
	return err
}

func (emailRepository) Transcript(ctx context.Context, q db.Querier, scope WebsiteSessionScope) (string, []visitorTranscriptMessage, error) {
	var site string
	if err := q.QueryRow(ctx, `SELECT COALESCE(NULLIF(display_name,''),'Website team') FROM channel_accounts WHERE id=$1::uuid AND org_id=$2::uuid AND channel='website'`, scope.AccountID, scope.OrganizationID).Scan(&site); err != nil {
		return "", nil, err
	}
	rows, err := q.Query(ctx, `SELECT direction,body_text FROM messages WHERE org_id=$1::uuid AND conversation_id=$2::uuid AND channel='website' AND kind='message'
		AND (direction='inbound' OR delivery_status IN ('submitted','accepted_by_provider','delivered','read')) ORDER BY sent_at,created_at,id`, scope.OrganizationID, scope.ConversationID)
	if err != nil {
		return "", nil, err
	}
	defer rows.Close()
	messages := make([]visitorTranscriptMessage, 0)
	for rows.Next() {
		var message visitorTranscriptMessage
		if err := rows.Scan(&message.Direction, &message.Body); err != nil {
			return "", nil, err
		}
		messages = append(messages, message)
	}
	if err := rows.Err(); err != nil {
		return "", nil, err
	}
	return site, messages, nil
}

func (emailRepository) OptedInReply(ctx context.Context, q db.Querier, orgID, conversationID, messageID string) (optedInReply, error) {
	var reply optedInReply
	err := q.QueryRow(ctx, `SELECT c.visitor_email_optin_email,m.body_text,v.last_seen_at
		FROM conversations c JOIN website_visitors v ON v.conversation_id=c.id AND v.org_id=c.org_id
		JOIN messages m ON m.id=$3::uuid AND m.conversation_id=c.id AND m.org_id=c.org_id AND m.kind='message'
		WHERE c.id=$1::uuid AND c.org_id=$2::uuid AND c.channel='website' AND c.visitor_email_optin_at IS NOT NULL`, conversationID, orgID, messageID).Scan(&reply.Recipient, &reply.Body, &reply.LastSeen)
	return reply, err
}

func (emailRepository) EmailReceipt(ctx context.Context, q db.Querier, orgID, conversationID string) (string, time.Time, error) {
	var email string
	var optedAt time.Time
	err := q.QueryRow(ctx, `SELECT visitor_email_optin_email,visitor_email_optin_at FROM conversations
		WHERE id=$1::uuid AND org_id=$2::uuid AND channel='website' AND visitor_email_optin_at IS NOT NULL`, conversationID, orgID).Scan(&email, &optedAt)
	return email, optedAt, err
}
