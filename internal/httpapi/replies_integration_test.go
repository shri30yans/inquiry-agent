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

	"github.com/zyphrlabs/inquiry-agent/internal/platform/config"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/dbtest"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/observability"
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
	server, err := New(f.DB, cfg, observability.NewLogger(observability.Options{Writer: io.Discard}))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	ts := httptest.NewServer(server.Handler())
	t.Cleanup(ts.Close)

	fx := &replyFixture{f: f, client: newClient(t, ts.URL), graph: newFakeGraph(t)}
	var session sessionResponse
	if status := fx.client.do("POST", "/api/signup", map[string]string{
		"name": "Owner", "email": uniqueEmail(t, "owner"), "password": testPassword, "organization": unique(t, "Replies"),
	}, &session); status != http.StatusCreated {
		t.Fatalf("signup status = %d", status)
	}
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
