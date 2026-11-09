//go:build integration

package httpapi

import (
	"context"
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/zyphrlabs/inquiry-agent/internal/delivery"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/config"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/dbtest"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/secrets"
)

// fakeGraph is a stand-in for Meta's Graph API that counts sends.
type fakeGraph struct {
	server *httptest.Server
	sends  atomic.Int32
	reject atomic.Bool
}

func newFakeGraph(t *testing.T) *fakeGraph {
	t.Helper()
	g := &fakeGraph{}
	g.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || !strings.HasSuffix(r.URL.Path, "/messages") {
			http.NotFound(w, r)
			return
		}
		g.sends.Add(1)
		w.Header().Set("Content-Type", "application/json")
		if g.reject.Load() {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"error":{"message":"Invalid parameter","type":"OAuthException","code":100}}`)
			return
		}
		_, _ = io.WriteString(w, `{"messaging_product":"whatsapp","messages":[{"id":"wamid.`+ids.New()+`"}]}`)
	}))
	t.Cleanup(g.server.Close)
	return g
}

type replyFixture struct {
	f             *dbtest.Fixture
	client        *apiClient
	graph         *fakeGraph
	org           string
	conversations [2]string
}

func newReplyFixture(t *testing.T) *replyFixture {
	t.Helper()
	f := dbtest.New(t)
	key := make([]byte, 32)
	cfg := config.Config{Mode: config.ModeDevelopment, BaseURL: "https://inquiry.test", Files: config.Files{Root: t.TempDir()}, EncryptionKey: base64.StdEncoding.EncodeToString(key)}
	server := newIntegrationServer(t, f.DB, cfg)
	ts := httptest.NewServer(server.Handler())
	t.Cleanup(ts.Close)

	fx := &replyFixture{f: f, client: newClient(t, ts.URL), graph: newFakeGraph(t)}
	session := createAccountSession(t, fx.client, uniqueEmail(t, "owner"), "Owner")
	fx.org = session.Workspaces[0].ID

	ctx := context.Background()
	accountID := ids.New()
	f.Exec(t, ctx, `
		INSERT INTO channel_accounts (id, org_id, channel, provider, status, from_address, settings)
		VALUES ($1::uuid, $2::uuid, 'whatsapp', 'whatsapp_cloud', 'active', '+15550003333',
		        jsonb_build_object('phone_number_id', $3::text, 'base_url', $4::text))`,
		accountID, fx.org, "reply-"+ids.New(), fx.graph.server.URL)
	box, err := secrets.NewRegistry(key)
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	sealed, err := box.Seal("test-access-token")
	if err != nil {
		t.Fatalf("Seal: %v", err)
	}
	f.Exec(t, ctx, `INSERT INTO channel_credentials (account_id, credential_key, secret_ciphertext) VALUES ($1::uuid, 'whatsapp_access_token', $2)`, accountID, sealed)
	for i := range fx.conversations {
		fx.conversations[i] = ids.New()
		f.Exec(t, ctx, `INSERT INTO conversations (id, org_id, account_id, channel, provider_thread_id) VALUES ($1::uuid, $2::uuid, $3::uuid, 'whatsapp', $4)`,
			fx.conversations[i], fx.org, accountID, "thread-"+fx.conversations[i])
		f.Exec(t, ctx, `
			INSERT INTO messages (org_id, conversation_id, account_id, direction, channel, provider_message_id, from_addr, body_text, sent_at)
			VALUES ($1::uuid, $2::uuid, $3::uuid, 'inbound', 'whatsapp', $4, '+919800000001', 'Hello', now())`,
			fx.org, fx.conversations[i], accountID, "wamid.in."+fx.conversations[i])
	}
	return fx
}

func (fx *replyFixture) reply(conversationID, requestID, body string) (int, deliveryResponse) {
	var out deliveryResponse
	status := fx.client.do("POST", "/api/conversations/"+conversationID+"/reply?org="+fx.org, map[string]string{"client_request_id": requestID, "body": body}, &out)
	return status, out
}

func (fx *replyFixture) outbound(t *testing.T, requestID string) (count int, state string) {
	t.Helper()
	err := fx.f.Pool.QueryRow(context.Background(), `SELECT count(*), COALESCE(max(delivery_status), '') FROM messages WHERE org_id = $1::uuid AND client_request_id = $2::uuid`, fx.org, requestID).Scan(&count, &state)
	if err != nil {
		t.Fatalf("load outbound: %v", err)
	}
	return count, state
}

func TestIntegrationReplyIsSentOnceForARepeatedRequest(t *testing.T) {
	fx := newReplyFixture(t)
	requestID := ids.New()

	status, out := fx.reply(fx.conversations[0], requestID, "Yes, it is still available.")
	if status != http.StatusOK || out.State != "accepted_by_provider" {
		t.Fatalf("first reply = %d %+v, want 200 accepted_by_provider", status, out)
	}
	status, out = fx.reply(fx.conversations[0], requestID, "Yes, it is still available.")
	if status != http.StatusOK || out.State != "accepted_by_provider" {
		t.Fatalf("repeated reply = %d %+v, want the original outcome", status, out)
	}
	if sends := fx.graph.sends.Load(); sends != 1 {
		t.Fatalf("provider sends = %d, want exactly 1", sends)
	}
	if count, state := fx.outbound(t, requestID); count != 1 || state != "accepted_by_provider" {
		t.Fatalf("outbound rows = %d (%s), want one accepted row", count, state)
	}

	if status, _ := fx.reply(fx.conversations[1], requestID, "Different conversation"); status != http.StatusConflict {
		t.Fatalf("request id reused on another conversation status = %d, want 409", status)
	}
	if status := fx.client.do("POST", "/api/conversations/"+fx.conversations[0]+"/reply?org="+fx.org, map[string]string{"body": "no id"}, nil); status != http.StatusBadRequest {
		t.Fatalf("reply without client_request_id status = %d, want 400", status)
	}
	if sends := fx.graph.sends.Load(); sends != 1 {
		t.Fatalf("provider sends after rejected requests = %d, want still 1", sends)
	}
}

func TestIntegrationWhatsAppTemplateIsRequiredOutsideCustomerServiceWindow(t *testing.T) {
	fx := newReplyFixture(t)
	ctx := context.Background()
	conversationID := fx.conversations[0]
	var detail conversationDetail
	if status := fx.client.do(http.MethodGet, "/api/conversations/"+conversationID+"?org="+fx.org, nil, &detail); status != http.StatusOK || !detail.WhatsAppServiceWindowOpen {
		t.Fatalf("new inbound WhatsApp conversation window = %d open=%v, want open", status, detail.WhatsAppServiceWindowOpen)
	}
	fx.f.Exec(t, ctx, `UPDATE messages SET sent_at=now()-interval '25 hours' WHERE conversation_id=$1::uuid AND direction='inbound'`, conversationID)
	if status := fx.client.do(http.MethodGet, "/api/conversations/"+conversationID+"?org="+fx.org, nil, &detail); status != http.StatusOK || detail.WhatsAppServiceWindowOpen {
		t.Fatalf("expired inbound WhatsApp conversation window = %d open=%v, want closed", status, detail.WhatsAppServiceWindowOpen)
	}

	freeTextRequestID := ids.New()
	if status, _ := fx.reply(conversationID, freeTextRequestID, "A free-text reply outside the service window"); status != http.StatusConflict {
		t.Fatalf("free-text reply outside the window status=%d, want %d", status, http.StatusConflict)
	}
	if sends := fx.graph.sends.Load(); sends != 0 {
		t.Fatalf("provider sends after blocked free-text reply=%d, want 0", sends)
	}
	if count, _ := fx.outbound(t, freeTextRequestID); count != 0 {
		t.Fatalf("blocked free-text reply created %d outbound rows, want 0", count)
	}

	var accountID string
	if err := fx.f.Pool.QueryRow(ctx, `SELECT account_id::text FROM conversations WHERE id=$1::uuid`, conversationID).Scan(&accountID); err != nil {
		t.Fatal(err)
	}
	templateID := ids.New()
	fx.f.Exec(t, ctx, `INSERT INTO message_templates(id,org_id,account_id,label,provider_template_name,language,body_parameter_count) VALUES($1::uuid,$2::uuid,$3::uuid,'Order status','order_status','en_US',0)`, templateID, fx.org, accountID)
	var result deliveryResponse
	templateRequestID := ids.New()
	status := fx.client.do(http.MethodPost, "/api/conversations/"+conversationID+"/reply?org="+fx.org, map[string]any{
		"client_request_id":   templateRequestID,
		"template_id":         templateID,
		"template_parameters": []string{},
	}, &result)
	if status != http.StatusOK || result.State != "accepted_by_provider" {
		t.Fatalf("approved template outside the window = %d %+v, want 200 accepted_by_provider", status, result)
	}
	if sends := fx.graph.sends.Load(); sends != 1 {
		t.Fatalf("provider sends after approved template=%d, want 1", sends)
	}
	var savedTemplateName string
	if err := fx.f.Pool.QueryRow(ctx, `SELECT template_name FROM messages WHERE org_id=$1::uuid AND client_request_id=$2::uuid`, fx.org, templateRequestID).Scan(&savedTemplateName); err != nil {
		t.Fatal(err)
	}
	if savedTemplateName != "order_status" {
		t.Fatalf("recorded template name=%q, want order_status", savedTemplateName)
	}
}

func TestIntegrationRejectedReplyIsRecordedAndNotRetriedUnderTheSameID(t *testing.T) {
	fx := newReplyFixture(t)
	fx.graph.reject.Store(true)
	requestID := ids.New()

	if status, _ := fx.reply(fx.conversations[0], requestID, "Hello"); status != http.StatusBadGateway {
		t.Fatalf("rejected reply status = %d, want 502", status)
	}
	if count, state := fx.outbound(t, requestID); count != 1 || state != "failed" {
		t.Fatalf("outbound rows = %d (%s), want one failed row", count, state)
	}
	fx.graph.reject.Store(false)
	if status, _ := fx.reply(fx.conversations[0], requestID, "Hello"); status != http.StatusConflict {
		t.Fatalf("retry under a failed request id status = %d, want 409", status)
	}
	if status, out := fx.reply(fx.conversations[0], ids.New(), "Hello"); status != http.StatusOK || out.State != "accepted_by_provider" {
		t.Fatalf("new attempt = %d %+v, want 200 accepted", status, out)
	}
	if sends := fx.graph.sends.Load(); sends != 2 {
		t.Fatalf("provider sends = %d, want 2 (the rejected one and the new attempt)", sends)
	}
}

func TestIntegrationWhatsAppReplyPersistsPhoneAndReplaysAfterNewInbound(t *testing.T) {
	fx := newReplyFixture(t)
	ctx := context.Background()
	conversationID := fx.conversations[0]
	coordinator, err := delivery.NewReplyCoordinator(fx.f.DB.Querier(), fx.f.DB)
	if err != nil {
		t.Fatalf("NewReplyCoordinator: %v", err)
	}
	target, err := coordinator.Target(ctx, fx.org, conversationID)
	if err != nil {
		t.Fatalf("load initial reply target: %v", err)
	}
	requestID := ids.New()
	reservation := delivery.ReplyReservation{
		OrganizationID: fx.org, ConversationID: conversationID, AccountID: target.AccountID,
		Channel: target.Channel, Body: "I can help with that.", ClientRequestID: requestID,
		SourceMessageID: target.SourceMessageID,
		Envelope: delivery.ReplyEnvelope{FromAddress: target.Address, FromName: target.DisplayName,
			To: []delivery.ReplyMailbox{{Address: target.Contact}}, InReplyTo: stringValue(target.ProviderMessageID), ThreadID: target.ThreadID},
	}
	firstMessageID, created, err := coordinator.Reserve(ctx, reservation)
	if err != nil || !created {
		t.Fatalf("Reserve first reply = (%q,%v,%v), want created", firstMessageID, created, err)
	}
	var savedRecipients []string
	if err := fx.f.Pool.QueryRow(ctx, `SELECT to_addrs::text[] FROM messages WHERE id=$1::uuid`, firstMessageID).Scan(&savedRecipients); err != nil {
		t.Fatalf("read saved phone recipient: %v", err)
	}
	if len(savedRecipients) != 1 || savedRecipients[0] != "+919800000001" {
		t.Fatalf("saved WhatsApp recipients = %#v, want the customer's phone number", savedRecipients)
	}
	if err := coordinator.Finish(ctx, fx.org, conversationID, firstMessageID, "wamid.reply.first", "accepted_by_provider", ""); err != nil {
		t.Fatalf("Finish first reply: %v", err)
	}

	// A new request id is an intentional follow-up. A completed human send must
	// not prevent a deliberate additional reply to the same inbound message.
	supplemental := reservation
	supplemental.ClientRequestID = ids.New()
	supplemental.Body = "One more detail: it is available today."
	secondMessageID, created, err := coordinator.Reserve(ctx, supplemental)
	if err != nil || !created {
		t.Fatalf("Reserve supplemental reply = (%q,%v,%v), want created", secondMessageID, created, err)
	}

	newSourceID := ids.New()
	fx.f.Exec(t, ctx, `INSERT INTO messages(id,org_id,conversation_id,account_id,direction,channel,provider_message_id,from_addr,body_text,sent_at,received_at)
		VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,'inbound','whatsapp',$5,'+919800000001','A newer question',now()-interval '2 days',now()+interval '1 minute')`,
		newSourceID, fx.org, conversationID, target.AccountID, "wamid.new."+newSourceID)
	fx.f.Exec(t, ctx, `UPDATE conversations SET unread_count=3,status='open' WHERE id=$1::uuid`, conversationID)
	if err := coordinator.Finish(ctx, fx.org, conversationID, secondMessageID, "wamid.reply.second", "accepted_by_provider", ""); err != nil {
		t.Fatalf("Finish supplemental reply: %v", err)
	}
	if err := coordinator.Finish(ctx, fx.org, conversationID, secondMessageID, "wamid.reply.second", "accepted_by_provider", ""); err != nil {
		t.Fatalf("repeat Finish for accepted reply: %v", err)
	}
	var unread int
	var messageCount int
	if err := fx.f.Pool.QueryRow(ctx, `SELECT unread_count,message_count FROM conversations WHERE id=$1::uuid`, conversationID).Scan(&unread, &messageCount); err != nil {
		t.Fatalf("load unread count: %v", err)
	}
	if unread != 3 {
		t.Fatalf("unread count after sending against an older inbound = %d, want 3", unread)
	}
	if messageCount != 2 {
		t.Fatalf("message count after a repeated finalization = %d, want 2", messageCount)
	}

	current, err := coordinator.Target(ctx, fx.org, conversationID)
	if err != nil {
		t.Fatalf("load current reply target: %v", err)
	}
	replay := reservation
	replay.SourceMessageID = current.SourceMessageID
	replay.Envelope = delivery.ReplyEnvelope{FromAddress: current.Address, FromName: current.DisplayName,
		To: []delivery.ReplyMailbox{{Address: current.Contact}}, InReplyTo: stringValue(current.ProviderMessageID), ThreadID: current.ThreadID}
	recorded, found, err := coordinator.CheckReplay(ctx, replay)
	if err != nil || !found || recorded.State != "accepted_by_provider" {
		t.Fatalf("replay after newer inbound = (%+v,%v,%v), want the original accepted result", recorded, found, err)
	}
}

func stringValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
