//go:build integration

package website

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/contacts"
	"github.com/zyphrlabs/inquiry-agent/internal/conversations"
	"github.com/zyphrlabs/inquiry-agent/internal/delivery"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/secrets"
	"github.com/zyphrlabs/inquiry-agent/internal/transactionalemail"
)

func websiteEmailQueue(t *testing.T, fx *websiteFixture) (*transactionalemail.Queue, *secrets.Registry) {
	t.Helper()
	box, err := secrets.NewRegistry(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	queue, err := transactionalemail.NewQueue(fx.f.DB.Querier(), box)
	if err != nil {
		t.Fatal(err)
	}
	fx.service.SetConversationEmail(queue)
	return queue, box
}

func TestIntegrationWebsiteConversationEmailRequiresValidEmailAndStoresEncryptedTranscript(t *testing.T) {
	fx := newWebsiteFixture(t)
	ctx := context.Background()
	_, box := websiteEmailQueue(t, fx)
	session := fx.newSession(t)
	recipient := fmt.Sprintf("visitor-%s@example.test", ids.New())
	inbound, _, err := fx.service.PostMessage(ctx, session.Token, websiteTestOrigin, ids.New(), "Where is my order?")
	if err != nil {
		t.Fatal(err)
	}
	var fromAddress string
	if err := fx.f.Pool.QueryRow(ctx, `SELECT from_address::text FROM channel_accounts WHERE id=$1::uuid`, fx.accountID).Scan(&fromAddress); err != nil {
		t.Fatal(err)
	}
	replies, err := delivery.NewReplyCoordinator(fx.f.DB.Querier(), fx.f.DB)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := replies.PublishWebsite(ctx, delivery.ReplyReservation{OrganizationID: fx.orgID, ConversationID: session.ConversationID, AccountID: fx.accountID,
		Channel: "website", Body: "We can help with that order.", ClientRequestID: ids.New(), SourceMessageID: inbound.ID,
		Envelope: delivery.ReplyEnvelope{FromAddress: fromAddress, To: []delivery.ReplyMailbox{{Address: "visitor:" + session.ID}}}}); err != nil {
		t.Fatal(err)
	}
	if err := fx.service.tx.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		_, err := fx.service.ingest.StoreSystemMessage(ctx, tx, conversations.SystemMessageInput{OrganizationID: fx.orgID, AccountID: fx.accountID,
			ConversationID: session.ConversationID, Kind: conversations.SystemMessageContactRequest, Body: "Where should we reach you?",
			Payload: json.RawMessage(`{"fields":["email"],"required_fields":["email"]}`)})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := fx.service.EmailConversation(ctx, session.Token, websiteTestOrigin, "invalid address"); err == nil {
		t.Fatal("invalid email was accepted")
	} else {
		var fieldErrors contacts.FieldErrors
		if !errors.As(err, &fieldErrors) || fieldErrors["email"] == "" {
			t.Fatalf("invalid email did not return field error: %v", err)
		}
	}
	var optedInAt *time.Time
	var invalidIdentityCount, outboxCount int
	if err := fx.f.Pool.QueryRow(ctx, `SELECT visitor_email_optin_at FROM conversations WHERE id=$1::uuid`, session.ConversationID).Scan(&optedInAt); err != nil {
		t.Fatal(err)
	}
	if err := fx.f.Pool.QueryRow(ctx, `SELECT count(*) FROM customer_identities WHERE org_id=$1::uuid AND kind='email'`, fx.orgID).Scan(&invalidIdentityCount); err != nil {
		t.Fatal(err)
	}
	if err := fx.f.Pool.QueryRow(ctx, `SELECT count(*) FROM transactional_email_outbox WHERE idempotency_key LIKE 'website-transcript:'||$1||':%'`, session.ConversationID).Scan(&outboxCount); err != nil {
		t.Fatal(err)
	}
	if optedInAt != nil || invalidIdentityCount != 0 || outboxCount != 0 {
		t.Fatalf("invalid email changed state: optin=%v identities=%d outbox=%d", optedInAt, invalidIdentityCount, outboxCount)
	}
	if err := fx.service.EmailConversation(ctx, session.Token, websiteTestOrigin, recipient); err != nil {
		t.Fatalf("EmailConversation: %v", err)
	}
	page, err := fx.service.ListMessages(ctx, session.Token, websiteTestOrigin, "", 20)
	if err != nil || !page.EmailOptedIn || page.HasVerifiedEmail {
		t.Fatalf("visitor email state page=%+v err=%v", page, err)
	}
	var outboxRecipient, ciphertext, key string
	if err := fx.f.Pool.QueryRow(ctx, `SELECT idempotency_key,recipient,payload_ciphertext FROM transactional_email_outbox WHERE template=$1 AND idempotency_key LIKE 'website-transcript:'||$2||':%'`, transactionalemail.TemplateWebsiteConversation, session.ConversationID).Scan(&key, &outboxRecipient, &ciphertext); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(ciphertext, secrets.Prefix) {
		t.Fatalf("transcript payload is not encrypted: %q", ciphertext)
	}
	var payload map[string]string
	plain, err := box.Open(ciphertext)
	if err != nil || json.Unmarshal([]byte(plain), &payload) != nil {
		t.Fatalf("decrypt transcript payload: %v", err)
	}
	if !strings.Contains(payload["transcript"], "You: Where is my order?") || !strings.Contains(payload["transcript"], "Website integration: We can help with that order.") || strings.Contains(payload["transcript"], "Where should we reach you?") {
		t.Fatalf("transcript did not contain only visible message text: %q", payload["transcript"])
	}
	if key != transcriptEmailKey(session.ConversationID, outboxRecipient) || inbound.ID == "" {
		t.Fatalf("transcript idempotency key or inbound message is missing: %q", key)
	}
	receipt, err := fx.service.EmailReceipt(ctx, fx.orgID, session.ConversationID)
	if err != nil || receipt == nil || receipt.State != "queued" {
		t.Fatalf("EmailReceipt = (%+v,%v)", receipt, err)
	}
}

func TestIntegrationWidgetEmailOfferHidesForVerifiedWebsiteEmail(t *testing.T) {
	fx := newWebsiteFixture(t)
	ctx := context.Background()
	session := fx.newSession(t)
	var customerID string
	if err := fx.f.Pool.QueryRow(ctx, `SELECT customer_id::text FROM conversations WHERE id=$1::uuid`, session.ConversationID).Scan(&customerID); err != nil {
		t.Fatal(err)
	}
	verifiedEmail := fmt.Sprintf("verified-%s@example.test", ids.New())
	if _, err := fx.f.Pool.Exec(ctx, `INSERT INTO customer_identities(org_id,customer_id,kind,value,raw_value,channel,verified_by,verified_at)
		VALUES($1::uuid,$2::uuid,'email',$3,$3,'website','verified_by_site',now())`, fx.orgID, customerID, verifiedEmail); err != nil {
		t.Fatal(err)
	}
	page, err := fx.service.ListMessages(ctx, session.Token, websiteTestOrigin, "", 20)
	if err != nil || !page.HasVerifiedEmail || page.EmailOptedIn {
		t.Fatalf("verified visitor email state page=%+v err=%v", page, err)
	}
}

func TestIntegrationOfflineWebsiteReplyUsesVisitorOptInAndLiveWindow(t *testing.T) {
	fx := newWebsiteFixture(t)
	ctx := context.Background()
	websiteEmailQueue(t, fx)
	session := fx.newSession(t)
	recipient := fmt.Sprintf("visitor-%s@example.test", ids.New())
	inbound, _, err := fx.service.PostMessage(ctx, session.Token, websiteTestOrigin, ids.New(), "Please follow up")
	if err != nil {
		t.Fatal(err)
	}
	if err := fx.service.EmailConversation(ctx, session.Token, websiteTestOrigin, recipient); err != nil {
		t.Fatal(err)
	}
	var fromAddress string
	if err := fx.f.Pool.QueryRow(ctx, `SELECT from_address::text FROM channel_accounts WHERE id=$1::uuid`, fx.accountID).Scan(&fromAddress); err != nil {
		t.Fatal(err)
	}
	coordinator, err := delivery.NewReplyCoordinator(fx.f.DB.Querier(), fx.f.DB)
	if err != nil {
		t.Fatal(err)
	}
	coordinator.SetWebsiteReplyPublisher(fx.service)
	reservation := delivery.ReplyReservation{OrganizationID: fx.orgID, ConversationID: session.ConversationID, AccountID: fx.accountID,
		Channel: "website", Body: "We found your order.", ClientRequestID: ids.New(), SourceMessageID: inbound.ID,
		Envelope: delivery.ReplyEnvelope{FromAddress: fromAddress, To: []delivery.ReplyMailbox{{Address: "visitor:" + session.ID}}}}
	if _, err := coordinator.PublishWebsite(ctx, reservation); err != nil {
		t.Fatal(err)
	}
	var liveCount int
	if err := fx.f.Pool.QueryRow(ctx, `SELECT count(*) FROM transactional_email_outbox WHERE template=$1 AND idempotency_key LIKE 'website-reply:'||$2||':%'`, transactionalemail.TemplateWebsiteReply, session.ConversationID).Scan(&liveCount); err != nil {
		t.Fatal(err)
	}
	if liveCount != 0 {
		t.Fatalf("live widget session sent %d email replies", liveCount)
	}
	fx.f.Exec(t, ctx, `UPDATE website_visitors SET last_seen_at=now()-interval '10 minutes' WHERE conversation_id=$1::uuid`, session.ConversationID)
	reservation.ClientRequestID = ids.New()
	reservation.Body = "The replacement is on its way."
	if _, err := coordinator.PublishWebsite(ctx, reservation); err != nil {
		t.Fatal(err)
	}
	if _, err := coordinator.PublishWebsite(ctx, reservation); err != nil {
		t.Fatal(err)
	}
	var replyCount int
	if err := fx.f.Pool.QueryRow(ctx, `SELECT count(*) FROM transactional_email_outbox WHERE template=$1 AND idempotency_key LIKE 'website-reply:'||$2||':%' AND recipient=$3`, transactionalemail.TemplateWebsiteReply, session.ConversationID, recipient).Scan(&replyCount); err != nil {
		t.Fatal(err)
	}
	if replyCount != 1 {
		t.Fatalf("offline reply email count=%d, want one", replyCount)
	}
}

func TestIntegrationSuppressedWebsiteReplyStillPublishesInWidget(t *testing.T) {
	fx := newWebsiteFixture(t)
	ctx := context.Background()
	websiteEmailQueue(t, fx)
	session := fx.newSession(t)
	recipient := fmt.Sprintf("visitor-%s@example.test", ids.New())
	inbound, _, err := fx.service.PostMessage(ctx, session.Token, websiteTestOrigin, ids.New(), "Please follow up")
	if err != nil {
		t.Fatal(err)
	}
	if err := fx.service.EmailConversation(ctx, session.Token, websiteTestOrigin, recipient); err != nil {
		t.Fatal(err)
	}
	suppressionEvent := "test:" + ids.New()
	if _, err := fx.f.Pool.Exec(ctx, `INSERT INTO transactional_email_events(sns_message_id,event_type) VALUES($1,'bounce')`, suppressionEvent); err != nil {
		t.Fatal(err)
	}
	if _, err := fx.f.Pool.Exec(ctx, `INSERT INTO transactional_email_suppressions(recipient,reason,sns_message_id) VALUES($1,'bounce',$2)`, recipient, suppressionEvent); err != nil {
		t.Fatal(err)
	}
	var fromAddress string
	if err := fx.f.Pool.QueryRow(ctx, `SELECT from_address::text FROM channel_accounts WHERE id=$1::uuid`, fx.accountID).Scan(&fromAddress); err != nil {
		t.Fatal(err)
	}
	fx.f.Exec(t, ctx, `UPDATE website_visitors SET last_seen_at=now()-interval '10 minutes' WHERE conversation_id=$1::uuid`, session.ConversationID)
	coordinator, err := delivery.NewReplyCoordinator(fx.f.DB.Querier(), fx.f.DB)
	if err != nil {
		t.Fatal(err)
	}
	coordinator.SetWebsiteReplyPublisher(fx.service)
	result, err := coordinator.PublishWebsite(ctx, delivery.ReplyReservation{OrganizationID: fx.orgID, ConversationID: session.ConversationID, AccountID: fx.accountID,
		Channel: "website", Body: "We will follow up here.", ClientRequestID: ids.New(), SourceMessageID: inbound.ID,
		Envelope: delivery.ReplyEnvelope{FromAddress: fromAddress, To: []delivery.ReplyMailbox{{Address: "visitor:" + session.ID}}}})
	if err != nil || result.State != "submitted" {
		t.Fatalf("suppressed visitor email blocked widget publication: result=%+v err=%v", result, err)
	}
	var replyEmails int
	if err := fx.f.Pool.QueryRow(ctx, `SELECT count(*) FROM transactional_email_outbox WHERE template=$1 AND idempotency_key LIKE 'website-reply:'||$2||':%'`, transactionalemail.TemplateWebsiteReply, session.ConversationID).Scan(&replyEmails); err != nil {
		t.Fatal(err)
	}
	if replyEmails != 0 {
		t.Fatalf("suppressed visitor received %d offline reply emails", replyEmails)
	}
}
