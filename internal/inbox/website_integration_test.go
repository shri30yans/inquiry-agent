//go:build integration

package inbox

import (
	"context"
	"crypto/sha256"
	"errors"
	"testing"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/integrations/email"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/clock"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/dbtest"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/secrets"
)

const websiteTestOrigin = "https://support.example.test"

type websiteFixture struct {
	f         *dbtest.Fixture
	orgID     string
	accountID string
	service   *WebsiteService
}

func newWebsiteFixture(t *testing.T) *websiteFixture {
	t.Helper()
	f := dbtest.New(t)
	ctx := context.Background()
	suffix, err := ids.RandomToken(8)
	if err != nil {
		t.Fatal(err)
	}
	orgID, accountID := ids.New(), ids.New()
	f.Exec(t, ctx, `INSERT INTO organizations(id,name,slug,status) VALUES($1::uuid,'Website integration',$2,'active')`, orgID, "website-"+suffix)
	f.Exec(t, ctx, `INSERT INTO channel_accounts(id,org_id,channel,provider,status,from_address,settings) VALUES($1::uuid,$2::uuid,'website','website_api','active',$3,$4::jsonb)`,
		accountID, orgID, "website-"+accountID, `{"allowed_origins":["`+websiteTestOrigin+`"]}`)
	service, err := NewWebsiteService(f.DB.Querier(), f.DB, clock.Real{})
	if err != nil {
		t.Fatal(err)
	}
	return &websiteFixture{f: f, orgID: orgID, accountID: accountID, service: service}
}

func (fx *websiteFixture) newSession(t *testing.T) WebsiteSession {
	t.Helper()
	session, err := fx.service.CreateSession(context.Background(), fx.accountID, websiteTestOrigin)
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	return session
}

func TestIntegrationWebsiteSessionsIsolateVisitorsAndIdempotentInbound(t *testing.T) {
	fx := newWebsiteFixture(t)
	ctx := context.Background()
	first, second := fx.newSession(t), fx.newSession(t)
	if first.ID == second.ID || first.ConversationID == second.ConversationID || first.Token == second.Token {
		t.Fatal("website sessions must have distinct tokens and conversations")
	}
	var storedHash []byte
	if err := fx.f.Pool.QueryRow(ctx, `SELECT token_hash FROM website_sessions WHERE id=$1::uuid`, first.ID).Scan(&storedHash); err != nil {
		t.Fatal(err)
	}
	if tokenHash := sha256.Sum256([]byte(first.Token)); len(storedHash) != len(tokenHash) || string(storedHash) != string(tokenHash[:]) {
		t.Fatal("website session table must contain only the SHA-256 token hash")
	}

	// A previously known email identity cannot be claimed by the anonymous
	// website session; website contacts are keyed only by a per-session ID.
	customerID := ids.New()
	fx.f.Exec(t, ctx, `INSERT INTO customers(id,org_id,display_name,source_channel) VALUES($1::uuid,$2::uuid,'Existing contact','manual')`, customerID, fx.orgID)
	fx.f.Exec(t, ctx, `INSERT INTO customer_identities(org_id,customer_id,kind,value,raw_value,channel,verified_by,verified_at) VALUES($1::uuid,$2::uuid,'email','visitor@example.test','visitor@example.test','manual','user',now())`, fx.orgID, customerID)
	var firstCustomerID, secondCustomerID string
	if err := fx.f.Pool.QueryRow(ctx, `SELECT customer_id::text FROM conversations WHERE id=$1::uuid`, first.ConversationID).Scan(&firstCustomerID); err != nil {
		t.Fatal(err)
	}
	if err := fx.f.Pool.QueryRow(ctx, `SELECT customer_id::text FROM conversations WHERE id=$1::uuid`, second.ConversationID).Scan(&secondCustomerID); err != nil {
		t.Fatal(err)
	}
	if firstCustomerID == customerID || secondCustomerID == customerID || firstCustomerID == secondCustomerID {
		t.Fatalf("website visitor contacts = (%s,%s), existing = %s", firstCustomerID, secondCustomerID, customerID)
	}

	requestID := ids.New()
	message, replayed, err := fx.service.PostMessage(ctx, first.Token, websiteTestOrigin, requestID, "  I need help with my order.  ")
	if err != nil || replayed || message.Direction != "inbound" || message.Body != "I need help with my order." {
		t.Fatalf("first PostMessage = (%+v,%v,%v)", message, replayed, err)
	}
	replay, replayed, err := fx.service.PostMessage(ctx, first.Token, websiteTestOrigin, requestID, "I need help with my order.")
	if err != nil || !replayed || replay.ID != message.ID {
		t.Fatalf("same-body replay = (%+v,%v,%v)", replay, replayed, err)
	}
	if _, _, err := fx.service.PostMessage(ctx, first.Token, websiteTestOrigin, requestID, "A different message"); !errors.Is(err, ErrWebsiteMessageConflict) {
		t.Fatalf("changed-body replay error = %v, want conflict", err)
	}
	firstPage, err := fx.service.ListMessages(ctx, first.Token, websiteTestOrigin, "", 20)
	if err != nil || len(firstPage.Messages) != 1 || firstPage.Messages[0].ID != message.ID {
		t.Fatalf("first visitor messages = (%+v,%v)", firstPage, err)
	}
	secondPage, err := fx.service.ListMessages(ctx, second.Token, websiteTestOrigin, "", 20)
	if err != nil || len(secondPage.Messages) != 0 {
		t.Fatalf("second visitor saw another session's messages: (%+v,%v)", secondPage, err)
	}

	fx.f.Exec(t, ctx, `UPDATE conversations SET status='resolved',resolved_at=now(),unread_count=0 WHERE id=$1::uuid`, first.ConversationID)
	if _, _, err := fx.service.PostMessage(ctx, first.Token, websiteTestOrigin, ids.New(), "A follow-up question"); err != nil {
		t.Fatal(err)
	}
	var status string
	var resolvedAt *time.Time
	var unread, count int
	if err := fx.f.Pool.QueryRow(ctx, `SELECT status,resolved_at,unread_count,message_count FROM conversations WHERE id=$1::uuid`, first.ConversationID).Scan(&status, &resolvedAt, &unread, &count); err != nil {
		t.Fatal(err)
	}
	if status != "open" || resolvedAt != nil || unread != 1 || count != 2 {
		t.Fatalf("new website inbound did not reopen conversation: status=%s resolved=%v unread=%d count=%d", status, resolvedAt, unread, count)
	}

	if err := fx.service.CheckOrigin(ctx, fx.accountID, "https://evil.example.test"); !errors.Is(err, ErrWebsiteOriginDenied) {
		t.Fatalf("unlisted origin error = %v, want denied", err)
	}
	fx.f.Exec(t, ctx, `UPDATE website_sessions SET expires_at=now()-interval '1 second' WHERE id=$1::uuid`, first.ID)
	if _, err := fx.service.ResolveSession(ctx, first.Token, websiteTestOrigin); !errors.Is(err, ErrWebsiteSessionInvalid) {
		t.Fatalf("expired session error = %v, want invalid", err)
	}
	if _, err := fx.service.ResolveSession(ctx, second.Token, websiteTestOrigin); err != nil {
		t.Fatalf("expiring one visitor session affected another: %v", err)
	}
}

func TestIntegrationWebsiteRepliesPublishLocallyThroughSharedReservation(t *testing.T) {
	fx := newWebsiteFixture(t)
	ctx := context.Background()
	session := fx.newSession(t)
	inbound, _, err := fx.service.PostMessage(ctx, session.Token, websiteTestOrigin, ids.New(), "Can someone help?")
	if err != nil {
		t.Fatal(err)
	}
	var accountAddress string
	if err := fx.f.Pool.QueryRow(ctx, `SELECT from_address::text FROM channel_accounts WHERE id=$1::uuid`, fx.accountID).Scan(&accountAddress); err != nil {
		t.Fatal(err)
	}
	reservation := ReplyReservation{OrganizationID: fx.orgID, ConversationID: session.ConversationID, AccountID: fx.accountID,
		Channel: "website", Body: "A teammate will be with you shortly.", ClientRequestID: ids.New(), SourceMessageID: inbound.ID,
		Envelope: ReplyEnvelope{FromAddress: accountAddress, To: []ReplyMailbox{{Address: "visitor:" + session.ID}}}}
	replies, err := NewReplyCoordinator(fx.f.DB.Querier(), fx.f.DB)
	if err != nil {
		t.Fatal(err)
	}
	first, err := replies.PublishWebsite(ctx, reservation)
	if err != nil || first.State != "submitted" {
		t.Fatalf("PublishWebsite = (%+v,%v)", first, err)
	}
	replay, err := replies.PublishWebsite(ctx, reservation)
	if err != nil || replay.State != "submitted" {
		t.Fatalf("website reply replay = (%+v,%v)", replay, err)
	}
	reservation.ClientRequestID = ids.New()
	reservation.Body = "I can also help with the next step."
	if _, err := replies.PublishWebsite(ctx, reservation); err != nil {
		t.Fatalf("supplemental website reply: %v", err)
	}
	page, err := fx.service.ListMessages(ctx, session.Token, websiteTestOrigin, "", 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Messages) != 3 || page.Messages[1].State != "submitted" || page.Messages[2].State != "submitted" {
		t.Fatalf("visitor messages after local reply publication = %+v", page.Messages)
	}
	var queued, unknown int
	if err := fx.f.Pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE delivery_status='queued'),count(*) FILTER (WHERE delivery_status='unknown') FROM messages WHERE conversation_id=$1::uuid AND direction='outbound'`, session.ConversationID).Scan(&queued, &unknown); err != nil {
		t.Fatal(err)
	}
	if queued != 0 || unknown != 0 {
		t.Fatalf("local publication left queued/uncertain replies: queued=%d unknown=%d", queued, unknown)
	}
}

func TestIntegrationAutomaticWebsiteReplyPublishesInClaimTransaction(t *testing.T) {
	fx := newWebsiteFixture(t)
	ctx := context.Background()
	session := fx.newSession(t)
	inbound, _, err := fx.service.PostMessage(ctx, session.Token, websiteTestOrigin, ids.New(), "Please ask the team to follow up")
	if err != nil {
		t.Fatal(err)
	}
	fallback := "A teammate will be with you shortly."
	fx.f.Exec(t, ctx, `INSERT INTO assistant_channel_policies(org_id,channel,reply_mode,handoff_message) VALUES($1::uuid,'website','safe_auto',$2)`, fx.orgID, fallback)
	draftID, requestID := ids.New(), ids.New()
	fx.f.Exec(t, ctx, `INSERT INTO drafts(id,org_id,conversation_id,channel,status,body_text,source,content_hash,source_message_id,reply_intent,auto_reply_state,auto_request_id,policy_snapshot)
		VALUES($1::uuid,$2::uuid,$3::uuid,'website','proposed',$4,'agent',repeat('0',64),$5::uuid,'team_followup','queued',$6::uuid,
		       jsonb_build_object('reply_mode','safe_auto','instructions','','handoff_message',$4::text))`, draftID, fx.orgID, session.ConversationID, fallback, inbound.ID, requestID)
	box, err := secrets.NewRegistry(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	sender, err := NewAutomaticReplySender(fx.f.DB.Querier(), fx.f.DB, box, email.Deps{Clock: clock.Real{}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	attempted, err := sender.SendPending(ctx, 5)
	if err != nil || attempted != 1 {
		t.Fatalf("SendPending = (%d,%v), want one local publication", attempted, err)
	}
	var autoState, draftStatus, outboundState, providerID string
	if err := fx.f.Pool.QueryRow(ctx, `SELECT auto_reply_state,status FROM drafts WHERE id=$1::uuid`, draftID).Scan(&autoState, &draftStatus); err != nil {
		t.Fatal(err)
	}
	if err := fx.f.Pool.QueryRow(ctx, `SELECT delivery_status,COALESCE(provider_message_id,'') FROM messages WHERE org_id=$1::uuid AND client_request_id=$2::uuid`, fx.orgID, requestID).Scan(&outboundState, &providerID); err != nil {
		t.Fatal(err)
	}
	if autoState != "sent" || draftStatus != "sent" || outboundState != "submitted" || providerID != "" {
		t.Fatalf("automatic website reply result: draft=(%s,%s) message=(%s,%q)", autoState, draftStatus, outboundState, providerID)
	}
	page, err := fx.service.ListMessages(ctx, session.Token, websiteTestOrigin, "", 20)
	if err != nil || len(page.Messages) != 2 || page.Messages[1].Body != fallback {
		t.Fatalf("visitor messages after automatic publication = (%+v,%v)", page, err)
	}
}
