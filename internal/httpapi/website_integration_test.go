//go:build integration

package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/assistant"
	"github.com/zyphrlabs/inquiry-agent/internal/inbox"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/config"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/dbtest"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

func TestIntegrationWebsiteVisitorToDraftApprovalAndPublishedReply(t *testing.T) {
	f := dbtest.New(t)
	ctx := context.Background()
	application := newIntegrationServer(t, f.DB, config.Config{Mode: config.ModeDevelopment, Files: config.Files{Root: t.TempDir()}})
	server := httptest.NewServer(application.Handler())
	defer server.Close()
	owner := newClient(t, server.URL)
	ws := createWorkspace(t, owner, uniqueEmail(t, "website-owner"), "Website Owner", unique(t, "Website"))
	org := ws.Workspaces[0].ID
	const origin = "https://shop.example.test"
	createChannel := func() string {
		t.Helper()
		var channel channelCreatedResponse
		code := owner.do("POST", "/api/channels?org="+org, map[string]any{"channel": "website", "name": "Shop inquiries", "settings": map[string]any{"allowed_origins": []string{origin}}}, &channel)
		if code != 201 || channel.Status != "active" {
			t.Fatalf("create website: %d %+v", code, channel)
		}
		return channel.ID
	}
	account := createChannel()
	path := "/public/v1/websites/" + account
	call := func(method, endpoint, requestOrigin, token string, body any, out any) int {
		t.Helper()
		var reader io.Reader
		if body != nil {
			raw, err := json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
			reader = bytes.NewReader(raw)
		}
		request, err := http.NewRequest(method, server.URL+endpoint, reader)
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Origin", requestOrigin)
		request.Header.Set("Content-Type", "application/json")
		if token != "" {
			request.Header.Set("Authorization", "Bearer "+token)
		}
		if method == "OPTIONS" {
			request.Header.Set("Access-Control-Request-Method", "POST")
			request.Header.Set("Access-Control-Request-Headers", "authorization,content-type")
		}
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		raw, err := io.ReadAll(response.Body)
		if err != nil {
			t.Fatal(err)
		}
		if response.StatusCode < 300 && requestOrigin == origin && response.Header.Get("Access-Control-Allow-Origin") != origin {
			t.Fatal("allowed response missing exact CORS origin")
		}
		if response.Header.Get("Cache-Control") != "no-store" {
			t.Fatal("visitor response is cacheable")
		}
		if response.StatusCode < 300 && out != nil {
			if err := json.Unmarshal(raw, out); err != nil {
				t.Fatalf("decode %s: %s %v", endpoint, raw, err)
			}
		}
		return response.StatusCode
	}
	if status := call("OPTIONS", path+"/messages", origin, "", nil, nil); status != 204 {
		t.Fatalf("preflight: %d", status)
	}
	if status := call("POST", path+"/sessions", "https://evil.example.test", "", map[string]any{}, nil); status != 403 {
		t.Fatalf("origin isolation: %d", status)
	}
	for _, requestOrigin := range []string{"", "null"} {
		if status := call("POST", path+"/sessions", requestOrigin, "", map[string]any{}, nil); status < 400 {
			t.Fatalf("invalid origin accepted: %q %d", requestOrigin, status)
		}
	}
	if status := call("POST", path+"/sessions", origin, "", map[string]any{"org_id": org}, nil); status != 400 {
		t.Fatalf("session accepts tenant selector: %d", status)
	}
	if status := call("POST", path+"/sessions", origin, "", json.RawMessage(`null`), nil); status != 400 {
		t.Fatalf("null session request accepted: %d", status)
	}
	var a, b inbox.WebsiteSession
	if status := call("POST", path+"/sessions", origin, "", map[string]any{}, &a); status != 201 {
		t.Fatalf("session A: %d", status)
	}
	if status := call("POST", path+"/sessions", origin, "", map[string]any{}, &b); status != 201 {
		t.Fatalf("session B: %d", status)
	}
	if a.Token == "" || a.Token == b.Token || a.ConversationID == b.ConversationID {
		t.Fatal("visitor scopes are shared")
	}
	for _, invalid := range []map[string]any{
		{"client_request_id": ids.New(), "body": strings.Repeat("x", inbox.WebsiteMaxMessageBytes+1)},
		{"client_request_id": ids.New(), "body": "hello", "conversation_id": b.ConversationID},
		{"client_request_id": ids.New(), "body": "   "},
	} {
		if status := call("POST", path+"/messages", origin, a.Token, invalid, nil); status != 400 {
			t.Fatalf("invalid message accepted: %d", status)
		}
	}
	requestID := ids.New()
	body := map[string]any{"client_request_id": requestID, "body": "Do you have the sample part in stock?"}
	var inbound inbox.WebsiteMessage
	if status := call("POST", path+"/messages", origin, a.Token, body, &inbound); status != 201 {
		t.Fatalf("inbound: %d", status)
	}
	var replay inbox.WebsiteMessage
	if status := call("POST", path+"/messages", origin, a.Token, body, &replay); status != 200 || replay.ID != inbound.ID {
		t.Fatalf("replay: %d %+v", status, replay)
	}
	if status := call("POST", path+"/messages", origin, a.Token, map[string]any{"client_request_id": requestID, "body": "Different intent"}, nil); status != 409 {
		t.Fatalf("changed replay: %d", status)
	}
	if status := call("GET", path+"/messages", origin, "", nil, nil); status != 401 {
		t.Fatalf("missing token: %d", status)
	}
	var other inbox.WebsiteMessagePage
	if status := call("GET", path+"/messages", origin, b.Token, nil, &other); status != 200 || len(other.Messages) != 0 {
		t.Fatalf("visitor B leaked history: %d %+v", status, other)
	}
	otherAccount := createChannel()
	if status := call("GET", "/public/v1/websites/"+otherAccount+"/messages", origin, a.Token, nil, nil); status != 401 {
		t.Fatalf("cross-account token: %d", status)
	}

	f.Exec(t, ctx, `INSERT INTO assistant_channel_policies(org_id,channel,reply_mode) VALUES($1::uuid,'website','draft_only')`, org)
	t.Cleanup(func() {
		f.Exec(t, context.Background(), `UPDATE assistant_channel_policies SET reply_mode='off' WHERE org_id=$1::uuid`, org)
	})
	repository, err := assistant.NewPostgresRepository(f.DB.Querier(), f.DB)
	if err != nil {
		t.Fatal(err)
	}
	generator := &deterministicWhatsAppGenerator{}
	bot, err := assistant.New(scenarioAssistantRepository{Repository: repository, orgID: org}, generator, 16000, nil)
	if err != nil {
		t.Fatal(err)
	}
	count, err := bot.GeneratePending(ctx, 5)
	if err != nil || count != 1 {
		t.Fatalf("website generation: %d %v", count, err)
	}
	var detail conversationDetail
	if status := owner.do("GET", "/api/conversations/"+a.ConversationID+"?org="+org, nil, &detail); status != 200 || len(detail.Drafts) != 1 || detail.Channel != "website" {
		t.Fatalf("operator inbox detail: %d %+v", status, detail)
	}
	var beforeApproval inbox.WebsiteMessagePage
	if status := call("GET", path+"/messages", origin, a.Token, nil, &beforeApproval); status != 200 || len(beforeApproval.Messages) != 1 {
		t.Fatalf("draft leaked to visitor: %d %+v", status, beforeApproval)
	}
	send := map[string]any{"client_request_id": ids.New(), "body": detail.Drafts[0].BodyText, "draft_id": detail.Drafts[0].ID}
	for i := 0; i < 2; i++ {
		var result deliveryResponse
		if status := owner.do("POST", "/api/conversations/"+a.ConversationID+"/reply?org="+org, send, &result); status != 200 || result.State != "submitted" {
			t.Fatalf("publish/replay: %d %+v", status, result)
		}
	}
	var published inbox.WebsiteMessagePage
	if status := call("GET", path+"/messages", origin, a.Token, nil, &published); status != 200 || len(published.Messages) != 2 {
		t.Fatalf("published history: %d %+v", status, published)
	}
	var small inbox.WebsiteMessagePage
	if status := call("GET", path+"/messages?limit=1", origin, a.Token, nil, &small); status != 200 || len(small.Messages) != 1 || small.NextCursor == "" {
		t.Fatalf("page cursor: %d %+v", status, small)
	}
	var previous inbox.WebsiteMessagePage
	if status := call("GET", path+"/messages?limit=1&before="+small.NextCursor, origin, a.Token, nil, &previous); status != 200 || len(previous.Messages) != 1 || previous.Messages[0].ID == small.Messages[0].ID {
		t.Fatalf("next page: %d %+v", status, previous)
	}
	// Current configuration is authoritative, including for issued sessions.
	f.Exec(t, ctx, `UPDATE channel_accounts SET settings='{"allowed_origins":["https://replacement.example.test"]}'::jsonb WHERE id=$1::uuid`, account)
	if status := call("GET", path+"/messages", origin, a.Token, nil, nil); status != 403 {
		t.Fatalf("removed origin accepted: %d", status)
	}
	f.Exec(t, ctx, `UPDATE channel_accounts SET settings='{"allowed_origins":["https://shop.example.test"]}'::jsonb,status='disabled' WHERE id=$1::uuid`, account)
	if status := call("GET", path+"/messages", origin, a.Token, nil, nil); status != 403 {
		t.Fatalf("disabled channel accepted: %d", status)
	}
	f.Exec(t, ctx, `UPDATE channel_accounts SET status='active' WHERE id=$1::uuid`, account)
	if status := call("DELETE", path+"/session", origin, a.Token, nil, nil); status != 204 {
		t.Fatalf("revoke: %d", status)
	}
	if status := call("GET", path+"/messages", origin, a.Token, nil, nil); status != 401 {
		t.Fatalf("revoked token still accepted: %d", status)
	}
}

func TestWebsiteJSONAndLimitsRejectBeforePersistence(t *testing.T) {
	w := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/", strings.NewReader(`{}`))
	r.Header.Set("Content-Type", "text/plain")
	if websiteJSON(w, r) || w.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("wrong content type accepted: %d", w.Code)
	}
	s := &Server{limits: newRequestLimits()}
	for i := 0; i < 2; i++ {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/", nil)
		r.RemoteAddr = "127.0.0.1:1000"
		allowed := s.websiteLimit(w, r, "session", 1, time.Minute)
		if allowed != (i == 0) {
			t.Fatalf("limit attempt %d allowed=%v", i, allowed)
		}
		if !allowed && (w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") == "") {
			t.Fatal("missing explicit retry limit")
		}
	}
}
