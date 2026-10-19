//go:build integration

package httpapi

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"github.com/zyphrlabs/inquiry-agent/internal/agents/agentstest"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/agents"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/config"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/dbtest"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
	"github.com/zyphrlabs/inquiry-agent/internal/runtime"
	"github.com/zyphrlabs/inquiry-agent/internal/website"
)

type websiteTestGenerator struct{}

func (websiteTestGenerator) Respond(_ context.Context, _ []runtime.ModelMessage, _ []runtime.ToolDefinition) (runtime.ModelResponse, error) {
	return runtime.ModelResponse{Text: agentstest.Handoff()}, nil
}

func TestIntegrationWebsiteVisitorToDraftApprovalAndPublishedReply(t *testing.T) {
	f := dbtest.New(t)
	ctx := context.Background()
	application := newIntegrationServerWithAgentGenerator(t, f.DB, config.Config{
		Mode:          config.ModeDevelopment,
		EncryptionKey: base64.StdEncoding.EncodeToString(make([]byte, 32)),
		Files:         config.Files{Root: t.TempDir()},
		LLM:           integrationLLMConfig(),
	}, integrationAgentGenerator{})
	server := httptest.NewServer(application.Handler())
	defer server.Close()
	owner := newClient(t, server.URL)
	ws := createAccountSession(t, owner, uniqueEmail(t, "website-owner"), "Website Owner")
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
			preflightMethod := "POST"
			if strings.HasSuffix(endpoint, "/config") {
				preflightMethod = "GET"
			}
			request.Header.Set("Access-Control-Request-Method", preflightMethod)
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
		if (response.StatusCode < 300 || response.StatusCode == http.StatusUnprocessableEntity) && out != nil {
			if err := json.Unmarshal(raw, out); err != nil {
				t.Fatalf("decode %s: %s %v", endpoint, raw, err)
			}
		}
		return response.StatusCode
	}
	if status := call("OPTIONS", path+"/messages", origin, "", nil, nil); status != 204 {
		t.Fatalf("preflight: %d", status)
	}
	if status := call("OPTIONS", path+"/config", origin, "", nil, nil); status != 204 {
		t.Fatalf("widget config preflight: %d", status)
	}
	var widgetConfig website.WebsiteWidgetConfig
	if status := call("GET", path+"/config", origin, "", nil, &widgetConfig); status != 200 {
		t.Fatalf("widget config: %d", status)
	}
	if widgetConfig.Title != "Chat with us" || widgetConfig.LauncherLabel != "Chat" || widgetConfig.Color != "#2563eb" || widgetConfig.SecondaryColor != "#0f8278" || widgetConfig.Roundness != "rounded" || widgetConfig.SendIcon != "arrow-up" {
		t.Fatalf("widget config defaults = %+v", widgetConfig)
	}
	if status := call("GET", path+"/config", "https://evil.example.test", "", nil, nil); status != 403 {
		t.Fatalf("untrusted origin received widget config: %d", status)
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
	var a, b website.WebsiteSession
	if status := call("POST", path+"/sessions", origin, "", json.RawMessage(`null`), &a); status != 201 {
		t.Fatalf("anonymous null session request: %d", status)
	}
	if status := call("POST", path+"/sessions", origin, "", map[string]any{}, &b); status != 201 {
		t.Fatalf("session B: %d", status)
	}
	if a.Token == "" || a.Token == b.Token || a.ConversationID == b.ConversationID {
		t.Fatal("visitor scopes are shared")
	}
	f.Exec(t, ctx, `UPDATE channel_accounts SET settings=$2::jsonb WHERE id=$1::uuid`, account,
		`{"allowed_origins":["`+origin+`"],"contact_capture":"before_chat","contact_fields":[{"name":"email","label":"Email","required":true}]}`)
	var contactPrompt website.WebsiteMessagePage
	if status := call("GET", path+"/messages", origin, a.Token, nil, &contactPrompt); status != 200 {
		t.Fatalf("load pre-chat contact request: %d", status)
	}
	var invalidContact struct {
		FieldErrors map[string]string `json:"field_errors"`
	}
	if status := call("POST", path+"/contact-request", origin, a.Token, map[string]string{"action": "answer", "email": "not-an-email"}, &invalidContact); status != http.StatusUnprocessableEntity || invalidContact.FieldErrors["email"] == "" {
		t.Fatalf("invalid email field validation: status=%d errors=%+v", status, invalidContact.FieldErrors)
	}
	if status := call("POST", path+"/contact-request", origin, a.Token, map[string]string{"action": "skip"}, nil); status != http.StatusNoContent {
		t.Fatalf("skip contact request after validation: %d", status)
	}
	f.Exec(t, ctx, `UPDATE channel_accounts SET settings=$2::jsonb WHERE id=$1::uuid`, account,
		`{"allowed_origins":["`+origin+`"]}`)
	var secretResult map[string]string
	if status := owner.do("POST", "/api/channels/"+account+"/website-identity-secret?org="+org, map[string]any{}, &secretResult); status != 201 || secretResult["secret"] == "" {
		t.Fatalf("generate identity secret: %d", status)
	}
	assertionRequest := func(secret string, expiresAt int64) map[string]string {
		payload, _ := json.Marshal(map[string]any{"external_id": "customer-42", "email": "returning@example.test", "name": "Returning Visitor", "expires_at": expiresAt})
		assertion := base64.RawURLEncoding.EncodeToString(payload)
		mac := hmac.New(sha256.New, []byte(secret))
		_, _ = mac.Write([]byte(assertion))
		return map[string]string{"claim": assertion, "signature": hex.EncodeToString(mac.Sum(nil))}
	}
	validIdentity := assertionRequest(secretResult["secret"], time.Now().Add(2*time.Minute).Unix())
	var identityResult map[string]string
	if status := call("POST", path+"/identity", origin, a.Token, validIdentity, &identityResult); status != 200 || identityResult["contact_id"] == "" || identityResult["provenance"] != "verified_by_site" {
		t.Fatalf("verify visitor identity: %d %+v", status, identityResult)
	}
	if status := call("POST", path+"/identity", origin, a.Token, validIdentity, nil); status != 200 {
		t.Fatalf("reused unexpired identity claim status=%d", status)
	}
	var verifiedBy string
	if err := f.Pool.QueryRow(ctx, `SELECT verified_by FROM customer_identities WHERE org_id=$1::uuid AND kind='email' AND value='returning@example.test'`, org).Scan(&verifiedBy); err != nil || verifiedBy != "verified_by_site" {
		t.Fatalf("verified identity provenance = %q, %v", verifiedBy, err)
	}
	expiredIdentity := assertionRequest(secretResult["secret"], time.Now().Add(-time.Hour).Unix())
	if status := call("POST", path+"/identity", origin, a.Token, expiredIdentity, nil); status != 401 {
		t.Fatalf("expired identity assertion status=%d", status)
	}
	invalidSignature := assertionRequest(secretResult["secret"], time.Now().Add(2*time.Minute).Unix())
	invalidSignature["signature"] = strings.Repeat("0", 64)
	if status := call("POST", path+"/identity", origin, a.Token, invalidSignature, nil); status != 401 {
		t.Fatalf("invalid identity signature status=%d", status)
	}
	rotatedSecret := map[string]string{}
	if status := owner.do("POST", "/api/channels/"+account+"/website-identity-secret?org="+org, map[string]any{}, &rotatedSecret); status != 201 || rotatedSecret["secret"] == secretResult["secret"] {
		t.Fatalf("rotate identity secret: %d", status)
	}
	if status := call("POST", path+"/identity", origin, a.Token, assertionRequest(secretResult["secret"], time.Now().Add(2*time.Minute).Unix()), nil); status != 401 {
		t.Fatalf("old identity secret still accepted: %d", status)
	}
	var resumed, concurrent website.WebsiteSession
	if status := call("POST", path+"/sessions", origin, "", map[string]any{"token": a.Token}, &resumed); status != 201 || resumed.ConversationID != a.ConversationID || resumed.Token != a.Token {
		t.Fatalf("resume visitor: %d %+v", status, resumed)
	}
	if status := call("POST", path+"/sessions", origin, "", map[string]any{"token": a.Token}, &concurrent); status != 201 || concurrent.ConversationID != a.ConversationID {
		t.Fatalf("concurrent resume forked visitor: %d %+v", status, concurrent)
	}
	for _, invalid := range []map[string]any{
		{"client_request_id": ids.New(), "body": strings.Repeat("x", website.WebsiteMaxMessageBytes+1)},
		{"client_request_id": ids.New(), "body": "hello", "conversation_id": b.ConversationID},
		{"client_request_id": ids.New(), "body": "   "},
	} {
		if status := call("POST", path+"/messages", origin, a.Token, invalid, nil); status != 400 {
			t.Fatalf("invalid message accepted: %d", status)
		}
	}
	requestID := ids.New()
	body := map[string]any{"client_request_id": requestID, "body": "Do you have the sample part in stock?"}
	var inbound website.WebsiteMessage
	if status := call("POST", path+"/messages", origin, a.Token, body, &inbound); status != 201 {
		t.Fatalf("inbound: %d", status)
	}
	// Expiring an access session does not expire the persistent visitor identity.
	concurrentTokenHash := sha256.Sum256([]byte(concurrent.Token))
	f.Exec(t, ctx, `UPDATE website_sessions SET expires_at=now()-interval '1 second' WHERE token_hash=$1`, concurrentTokenHash[:])
	var nextDay website.WebsiteSession
	if status := call("POST", path+"/sessions", origin, "", map[string]any{"token": concurrent.Token}, &nextDay); status != 201 || nextDay.ConversationID != a.ConversationID {
		t.Fatalf("resume after access expiry: %d %+v", status, nextDay)
	}
	var resumedHistory website.WebsiteMessagePage
	if status := call("GET", path+"/messages", origin, nextDay.Token, nil, &resumedHistory); status != 200 || len(resumedHistory.Messages) != 2 || resumedHistory.Messages[0].Kind != "contact_request" || resumedHistory.Messages[1].ID != inbound.ID {
		t.Fatalf("resume history: %d %+v", status, resumedHistory)
	}
	var replay website.WebsiteMessage
	if status := call("POST", path+"/messages", origin, nextDay.Token, body, &replay); status != 200 || replay.ID != inbound.ID {
		t.Fatalf("replay: %d %+v", status, replay)
	}
	if status := call("POST", path+"/messages", origin, nextDay.Token, map[string]any{"client_request_id": requestID, "body": "Different intent"}, nil); status != 409 {
		t.Fatalf("changed replay: %d", status)
	}
	if status := call("GET", path+"/messages", origin, "", nil, nil); status != 401 {
		t.Fatalf("missing token: %d", status)
	}
	var other website.WebsiteMessagePage
	if status := call("GET", path+"/messages", origin, b.Token, nil, &other); status != 200 || len(other.Messages) != 0 {
		t.Fatalf("visitor B leaked history: %d %+v", status, other)
	}
	otherAccount := createChannel()
	if status := call("GET", "/public/v1/websites/"+otherAccount+"/messages", origin, nextDay.Token, nil, nil); status != 401 {
		t.Fatalf("cross-account token: %d", status)
	}

	var websiteAgent agentResponse
	if status := owner.do(http.MethodPost, "/api/agents?org="+org, agentInput{Name: "Website test Agent", Instructions: "Route visitor questions to the support team."}, &websiteAgent); status != http.StatusCreated {
		t.Fatalf("create website Agent: %d", status)
	}
	if status := owner.do(http.MethodPost, "/api/agents/"+websiteAgent.ID+"/publish?org="+org, map[string]int64{"expected_revision": websiteAgent.Revision}, nil); status != http.StatusCreated {
		t.Fatalf("publish website Agent: %d", status)
	}
	var websitePolicy handlingPolicyResponse
	if status := owner.do(http.MethodPost, "/api/handling-policies?org="+org, handlingPolicyInput{
		Name: "Website test handling", ResponseMode: "draft_only", HandoffMessage: "A teammate will follow up.", AgentID: &websiteAgent.ID,
	}, &websitePolicy); status != http.StatusCreated {
		t.Fatalf("create website handling policy: %d", status)
	}
	if status := owner.do(http.MethodPut, "/api/channels/"+account+"/handling-policy?org="+org, map[string]string{"policy_id": websitePolicy.ID}, nil); status != http.StatusNoContent {
		t.Fatalf("assign website handling policy: %d", status)
	}
	repository, err := agents.NewPostgresRepository(f.DB.Querier(), f.DB)
	if err != nil {
		t.Fatal(err)
	}
	generator := websiteTestGenerator{}
	bot, err := agents.New(scenarioAssistantRepository{Repository: repository, orgID: org}, generator, agentstest.ApprovingVerifier{}, 16000, runtime.DefaultLoopConfig(), nil, newIntegrationUnansweredRecorder(t, f.DB), newIntegrationAssistantTools(t, f.DB, repository)...)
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
	var beforeApproval website.WebsiteMessagePage
	if status := call("GET", path+"/messages", origin, nextDay.Token, nil, &beforeApproval); status != 200 || len(beforeApproval.Messages) != 2 {
		t.Fatalf("draft leaked to visitor: %d %+v", status, beforeApproval)
	}
	send := map[string]any{"client_request_id": ids.New(), "body": detail.Drafts[0].BodyText, "draft_id": detail.Drafts[0].ID}
	for i := 0; i < 2; i++ {
		var result deliveryResponse
		if status := owner.do("POST", "/api/conversations/"+a.ConversationID+"/reply?org="+org, send, &result); status != 200 || result.State != "submitted" {
			t.Fatalf("publish/replay: %d %+v", status, result)
		}
	}
	var published website.WebsiteMessagePage
	if status := call("GET", path+"/messages", origin, nextDay.Token, nil, &published); status != 200 || len(published.Messages) != 3 {
		t.Fatalf("published history: %d %+v", status, published)
	}
	var small website.WebsiteMessagePage
	if status := call("GET", path+"/messages?limit=1", origin, nextDay.Token, nil, &small); status != 200 || len(small.Messages) != 1 || small.NextCursor == "" {
		t.Fatalf("page cursor: %d %+v", status, small)
	}
	var previous website.WebsiteMessagePage
	if status := call("GET", path+"/messages?limit=1&before="+small.NextCursor, origin, nextDay.Token, nil, &previous); status != 200 || len(previous.Messages) != 1 || previous.Messages[0].ID == small.Messages[0].ID {
		t.Fatalf("next page: %d %+v", status, previous)
	}
	f.Exec(t, ctx, `UPDATE channel_accounts SET settings='{"allowed_origins":["https://shop.example.test"],"widget":{"launcher_label":"Ask us","title":"Shop support","greeting":"How can we help?","color":"#123abc","secondary_color":"#d97706","roundness":"square","send_icon":"arrow-right"}}'::jsonb WHERE id=$1::uuid`, account)
	var updatedWidgetConfig website.WebsiteWidgetConfig
	if status := call("GET", path+"/config", origin, "", nil, &updatedWidgetConfig); status != 200 || updatedWidgetConfig.Title != "Shop support" || updatedWidgetConfig.Color != "#123abc" || updatedWidgetConfig.SecondaryColor != "#d97706" || updatedWidgetConfig.Roundness != "square" || updatedWidgetConfig.SendIcon != "arrow-right" {
		t.Fatalf("saved widget settings not reflected in public config: %d %+v", status, updatedWidgetConfig)
	}
	// Current configuration is authoritative, including for issued sessions.
	f.Exec(t, ctx, `UPDATE channel_accounts SET settings='{"allowed_origins":["https://replacement.example.test"]}'::jsonb WHERE id=$1::uuid`, account)
	if status := call("GET", path+"/messages", origin, nextDay.Token, nil, nil); status != 403 {
		t.Fatalf("removed origin accepted: %d", status)
	}
	f.Exec(t, ctx, `UPDATE channel_accounts SET settings='{"allowed_origins":["https://shop.example.test"]}'::jsonb,status='disabled' WHERE id=$1::uuid`, account)
	if status := call("GET", path+"/messages", origin, nextDay.Token, nil, nil); status != 403 {
		t.Fatalf("disabled channel accepted: %d", status)
	}
	f.Exec(t, ctx, `UPDATE channel_accounts SET status='active' WHERE id=$1::uuid`, account)
	if status := call("DELETE", path+"/session", origin, nextDay.Token, nil, nil); status != 204 {
		t.Fatalf("revoke: %d", status)
	}
	if status := call("GET", path+"/messages", origin, nextDay.Token, nil, nil); status != 401 {
		t.Fatalf("revoked token still accepted: %d", status)
	}
	if status := owner.do("DELETE", "/api/conversations/"+b.ConversationID+"/website-visitor?org="+org, nil, nil); status != 204 {
		t.Fatalf("staff visitor revoke: %d", status)
	}
	if status := call("GET", path+"/messages", origin, b.Token, nil, nil); status != 401 {
		t.Fatalf("staff-revoked visitor token accepted: %d", status)
	}
	var diagnostics website.WebsiteDiagnostics
	if status := owner.do("GET", "/api/channels/"+account+"/website-diagnostics?org="+org, nil, &diagnostics); status != 200 || diagnostics.LastSeenOrigin != origin || diagnostics.OriginRejections == 0 || diagnostics.LastSeenAt == nil {
		t.Fatalf("website diagnostics: %d %+v", status, diagnostics)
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
