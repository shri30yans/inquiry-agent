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
	"errors"
	"fmt"
	"github.com/zyphrlabs/inquiry-agent/internal/agents/agentstest"
	"github.com/zyphrlabs/inquiry-agent/internal/conversations"
	"github.com/zyphrlabs/inquiry-agent/internal/delivery"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/agents"
	"github.com/zyphrlabs/inquiry-agent/internal/channelsync"
	"github.com/zyphrlabs/inquiry-agent/internal/integrations/messaging"
	_ "github.com/zyphrlabs/inquiry-agent/internal/integrations/messaging/whatsappcloud"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/clock"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/config"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/dbtest"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/secrets"
	"github.com/zyphrlabs/inquiry-agent/internal/runtime"
	whatsappwebhook "github.com/zyphrlabs/inquiry-agent/internal/webhooks/whatsapp"
)

const (
	e2eWhatsAppAppSecret = "integration-test-meta-app-secret"
	e2eWhatsAppVerify    = "integration-test-verify-token"
	e2eWhatsAppToken     = "integration-test-access-token"
)

type deterministicWhatsAppGenerator struct {
	calls int
	input agents.GenerationInput
}

func (g *deterministicWhatsAppGenerator) Respond(_ context.Context, messages []runtime.ModelMessage, _ []runtime.ToolDefinition) (runtime.ModelResponse, error) {
	g.calls++
	if len(messages) == 0 {
		return runtime.ModelResponse{}, errors.New("missing runtime prompt")
	}
	if err := json.Unmarshal([]byte(messages[len(messages)-1].Content), &g.input); err != nil {
		return runtime.ModelResponse{}, err
	}
	return runtime.ModelResponse{Text: agentstest.Reply("answer", agentstest.Courtesy("Yes, we have it in stock."))}, nil
}

type capturedGraphSend struct {
	method        string
	path          string
	authorization string
	contentType   string
	body          []byte
}

type whatsAppGraphStub struct {
	server *httptest.Server
	mu     sync.Mutex
	sends  []capturedGraphSend
}

func newWhatsAppGraphStub(t *testing.T) *whatsAppGraphStub {
	t.Helper()
	stub := &whatsAppGraphStub{}
	stub.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, "read request", http.StatusBadRequest)
			return
		}
		stub.mu.Lock()
		stub.sends = append(stub.sends, capturedGraphSend{
			method: r.Method, path: r.URL.Path, authorization: r.Header.Get("Authorization"),
			contentType: r.Header.Get("Content-Type"), body: append([]byte(nil), body...),
		})
		stub.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"messaging_product":"whatsapp","contacts":[{"input":"919800000001","wa_id":"919800000001"}],"messages":[{"id":"wamid.e2e.%s","message_status":"accepted"}]}`, ids.New())
	}))
	t.Cleanup(stub.server.Close)
	return stub
}

func (s *whatsAppGraphStub) lastSend() (capturedGraphSend, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.sends) == 0 {
		return capturedGraphSend{}, false
	}
	return s.sends[len(s.sends)-1], true
}

func signWhatsAppWebhook(body []byte) string {
	mac := hmac.New(sha256.New, []byte(e2eWhatsAppAppSecret))
	_, _ = mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

// Other integration packages share this scratch database. Scope only the
// candidate scan to this scenario; claims, retrieval and writes remain real.
type scenarioAssistantRepository struct {
	agents.Repository
	orgID string
}

func (r scenarioAssistantRepository) Pending(ctx context.Context, limit, attempts int) ([]runtime.Candidate, error) {
	items, err := r.Repository.Pending(ctx, 10000, attempts)
	if err != nil {
		return nil, err
	}
	selected := make([]runtime.Candidate, 0, limit)
	for _, item := range items {
		if item.OrgID == r.orgID && len(selected) < limit {
			selected = append(selected, item)
		}
	}
	return selected, nil
}

func TestIntegrationWhatsAppWebhookDraftAndReplyEndToEnd(t *testing.T) {
	f := dbtest.New(t)
	ctx := context.Background()
	key := make([]byte, 32)
	graph := newWhatsAppGraphStub(t)
	cfg := config.Config{
		Mode: config.ModeDevelopment, BaseURL: "https://inquiry.test",
		Files:         config.Files{Root: t.TempDir()},
		EncryptionKey: base64.StdEncoding.EncodeToString(key),
		// The route requires a configured provider before it permits enabling drafts.
		// Generation below uses a deterministic local implementation instead of an LLM.
		LLM:      integrationLLMConfig(),
		WhatsApp: config.WhatsApp{AppSecret: e2eWhatsAppAppSecret, VerifyToken: e2eWhatsAppVerify},
	}
	application := newIntegrationServerWithAgentGenerator(t, f.DB, cfg, integrationAgentGenerator{})
	provider, err := messaging.ForProviderWithDeps(messaging.ProviderWhatsAppCloud, messaging.Deps{Clock: clock.Real{}})
	if err != nil {
		t.Fatalf("create WhatsApp provider: %v", err)
	}
	verifier, ok := provider.(messaging.WebhookVerifier)
	if !ok {
		t.Fatal("WhatsApp provider does not implement webhook verification")
	}
	statusService, err := delivery.NewWhatsAppStatusService(f.DB, clock.Real{})
	if err != nil {
		t.Fatalf("create WhatsApp status service: %v", err)
	}
	ingestor, err := channelsync.NewWhatsAppIngestor(f.DB, clock.Real{}, conversations.NewIngest(nil, 0, nil), statusService)
	if err != nil {
		t.Fatalf("create WhatsApp ingestor: %v", err)
	}
	webhook, err := whatsappwebhook.NewHandler(verifier, ingestor, e2eWhatsAppAppSecret, e2eWhatsAppVerify)
	if err != nil {
		t.Fatalf("create WhatsApp webhook handler: %v", err)
	}
	mux := http.NewServeMux()
	mux.Handle("/api/", application.Handler())
	mux.Handle("/webhooks/whatsapp", webhook)
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	client := newClient(t, server.URL)
	session := createAccountSession(t, client, uniqueEmail(t, "wa-e2e-owner"), "WhatsApp E2E Owner")
	orgID := session.Workspaces[0].ID

	// Provider phone-number IDs are globally unique within the integration DB,
	// whose rows survive between runs. Keep the fixture unique on reruns.
	phoneNumberID := fmt.Sprintf("%d", time.Now().UnixNano())
	const wabaID = "987654321098765"
	const customerWaID = "919800000001"
	const inboundMessageID = "wamid.e2e.inbound.1"
	const inboundText = "Do you have the sample part in stock?"
	accountID := ids.New()
	sealedToken, err := secrets.NewRegistry(key)
	if err != nil {
		t.Fatalf("create test secret registry: %v", err)
	}
	ciphertext, err := sealedToken.Seal(e2eWhatsAppToken)
	if err != nil {
		t.Fatalf("seal test WhatsApp token: %v", err)
	}
	f.Exec(t, ctx, `
		INSERT INTO channel_accounts (id,org_id,channel,provider,status,display_name,from_address,settings)
		VALUES ($1::uuid,$2::uuid,'whatsapp','whatsapp_cloud','active','E2E WhatsApp','+15550003333',
		        jsonb_build_object('phone_number_id',$3::text,'waba_id',$4::text,'base_url',$5::text))`,
		accountID, orgID, phoneNumberID, wabaID, graph.server.URL)
	f.Exec(t, ctx, `INSERT INTO channel_credentials(account_id,credential_key,secret_ciphertext) VALUES($1::uuid,'whatsapp_access_token',$2)`, accountID, ciphertext)

	whatsAppGuidance := "WhatsApp replies should be concise and confirm stock status directly."
	var agent agentResponse
	if status := client.do(http.MethodPost, "/api/agents?org="+orgID, agentInput{Name: "WhatsApp support", Instructions: whatsAppGuidance}, &agent); status != http.StatusCreated {
		t.Fatalf("create WhatsApp Agent: %d", status)
	}
	if status := client.do(http.MethodPost, "/api/agents/"+agent.ID+"/publish?org="+orgID, map[string]int64{"expected_revision": agent.Revision}, nil); status != http.StatusCreated {
		t.Fatalf("publish WhatsApp Agent: %d", status)
	}
	agentID := agent.ID
	var supportPolicyID string
	if err := f.Pool.QueryRow(ctx, `INSERT INTO handling_policies(org_id,name,response_mode,agent_id,handoff_message) VALUES($1::uuid,'WhatsApp support handling','draft_only',$2::uuid,'I’m checking with the team.') RETURNING id::text`, orgID, agentID).Scan(&supportPolicyID); err != nil {
		t.Fatal(err)
	}
	f.Exec(t, ctx, `UPDATE channel_policy_assignments SET handling_policy_id=$3::uuid WHERE org_id=$1::uuid AND channel_account_id=$2::uuid AND is_default`, orgID, accountID, supportPolicyID)

	webhookBody := []byte(fmt.Sprintf(`{"object":"whatsapp_business_account","entry":[{"id":"%s","changes":[{"field":"messages","value":{"messaging_product":"whatsapp","metadata":{"display_phone_number":"15550003333","phone_number_id":"%s"},"contacts":[{"profile":{"name":"Priya Sharma"},"wa_id":"%s"}],"messages":[{"from":"%s","id":"%s","timestamp":"%d","type":"text","text":{"body":"%s"}}]}}]}]}`,
		wabaID, phoneNumberID, customerWaID, customerWaID, inboundMessageID, time.Now().Unix(), inboundText))
	postWebhook := func(body []byte, signature string) int {
		t.Helper()
		req, err := http.NewRequest(http.MethodPost, server.URL+"/webhooks/whatsapp", bytes.NewReader(body))
		if err != nil {
			t.Fatalf("create webhook request: %v", err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Hub-Signature-256", signature)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("send signed webhook: %v", err)
		}
		defer res.Body.Close()
		return res.StatusCode
	}
	if status := postWebhook(webhookBody, "sha256="+strings.Repeat("0", sha256.Size*2)); status != http.StatusUnauthorized {
		t.Fatalf("forged webhook signature status = %d, want 401", status)
	}
	var rejectedMessages, rejectedEvents int
	if err := f.Pool.QueryRow(ctx, `SELECT count(*) FROM messages WHERE org_id=$1::uuid AND account_id=$2::uuid`, orgID, accountID).Scan(&rejectedMessages); err != nil {
		t.Fatalf("count messages after forged webhook: %v", err)
	}
	if err := f.Pool.QueryRow(ctx, `SELECT count(*) FROM provider_events WHERE org_id=$1::uuid AND account_id=$2::uuid`, orgID, accountID).Scan(&rejectedEvents); err != nil {
		t.Fatalf("count events after forged webhook: %v", err)
	}
	if rejectedMessages != 0 || rejectedEvents != 0 {
		t.Fatalf("forged webhook wrote %d messages and %d provider events before signature verification", rejectedMessages, rejectedEvents)
	}
	if status := postWebhook(webhookBody, signWhatsAppWebhook(webhookBody)); status != http.StatusOK {
		t.Fatalf("signed webhook status = %d, want 200", status)
	}
	// Meta retries are expected: the HTTP ingress, provider event and message
	// identity must remain idempotent across a byte-identical redelivery.
	if status := postWebhook(webhookBody, signWhatsAppWebhook(webhookBody)); status != http.StatusOK {
		t.Fatalf("redelivered webhook status = %d, want 200", status)
	}

	var conversationID string
	if err := f.Pool.QueryRow(ctx, `SELECT id::text FROM conversations WHERE org_id=$1::uuid AND account_id=$2::uuid AND provider_thread_id=$3`, orgID, accountID, "wa_id:"+customerWaID).Scan(&conversationID); err != nil {
		t.Fatalf("load ingested conversation: %v", err)
	}
	var inboundCount, providerEventCount int
	if err := f.Pool.QueryRow(ctx, `SELECT count(*) FROM messages WHERE org_id=$1::uuid AND account_id=$2::uuid AND direction='inbound' AND provider_message_id=$3`, orgID, accountID, inboundMessageID).Scan(&inboundCount); err != nil {
		t.Fatalf("count ingested message: %v", err)
	}
	var providerEventStatus string
	var signatureVerified bool
	if err := f.Pool.QueryRow(ctx, `SELECT count(*), max(status), bool_and(signature_verified) FROM provider_events WHERE org_id=$1::uuid AND account_id=$2::uuid AND delivery_id=$3`, orgID, accountID, inboundMessageID+":received").Scan(&providerEventCount, &providerEventStatus, &signatureVerified); err != nil {
		t.Fatalf("count ingested provider event: %v", err)
	}
	if inboundCount != 1 || providerEventCount != 1 || providerEventStatus != "processed" || !signatureVerified {
		t.Fatalf("after duplicate webhook: inbound messages=%d provider events=%d status=%q signature_verified=%v, want one processed verified event and one message", inboundCount, providerEventCount, providerEventStatus, signatureVerified)
	}

	generator := &deterministicWhatsAppGenerator{}
	repository, err := agents.NewPostgresRepository(f.DB.Querier(), f.DB)
	if err != nil {
		t.Fatalf("create assistant repository: %v", err)
	}
	bot, err := agents.New(scenarioAssistantRepository{Repository: repository, orgID: orgID}, generator, agentstest.ApprovingVerifier{}, 16000, runtime.DefaultLoopConfig(), nil, newIntegrationUnansweredRecorder(t, f.DB), newIntegrationAssistantTools(t, f.DB, repository)...)
	if err != nil {
		t.Fatalf("create assistant service: %v", err)
	}
	created, err := bot.GeneratePending(ctx, 5)
	if err != nil {
		t.Fatalf("generate pending drafts: %v", err)
	}
	if created != 1 || generator.calls != 1 {
		t.Fatalf("draft generation created=%d generator calls=%d, want 1 each", created, generator.calls)
	}
	if generator.input.Channel != "whatsapp" || generator.input.AgentGuidance != whatsAppGuidance || len(generator.input.History) != 1 || generator.input.History[0].Role != "user" || generator.input.History[0].Content != inboundText {
		t.Fatalf("generator received unexpected context: %+v", generator.input)
	}

	var detail conversationDetail
	if status := client.do(http.MethodGet, "/api/conversations/"+conversationID+"?org="+orgID, nil, &detail); status != http.StatusOK {
		t.Fatalf("conversation detail status = %d, want 200", status)
	}
	if len(detail.Messages) != 1 || detail.Messages[0].BodyText != inboundText || detail.Contact == nil || detail.Contact.DisplayName != "Priya Sharma" || len(detail.Drafts) != 1 || detail.Drafts[0].BodyText != "Yes, we have it in stock." {
		t.Fatalf("conversation view did not expose the inbound message and generated draft: %+v", detail)
	}
	requestID := ids.New()
	var outcome deliveryResponse
	if status := client.do(http.MethodPost, "/api/conversations/"+conversationID+"/reply?org="+orgID, map[string]string{
		"client_request_id": requestID,
		"draft_id":          detail.Drafts[0].ID,
		"body":              detail.Drafts[0].BodyText,
	}, &outcome); status != http.StatusOK || outcome.State != "accepted_by_provider" {
		t.Fatalf("reply outcome = %+v status=%d, want accepted_by_provider / 200", outcome, status)
	}

	sent, ok := graph.lastSend()
	if !ok {
		t.Fatal("reply API did not call the local Graph endpoint")
	}
	if sent.method != http.MethodPost || sent.path != "/v26.0/"+phoneNumberID+"/messages" || sent.authorization != "Bearer "+e2eWhatsAppToken || sent.contentType != "application/json" {
		t.Fatalf("Graph request = %+v, has wrong route or credentials", sent)
	}
	var graphBody struct {
		MessagingProduct string `json:"messaging_product"`
		To               string `json:"to"`
		Type             string `json:"type"`
		Text             struct {
			Body string `json:"body"`
		} `json:"text"`
		Context struct {
			MessageID string `json:"message_id"`
		} `json:"context"`
	}
	if err := json.Unmarshal(sent.body, &graphBody); err != nil {
		t.Fatalf("decode Graph request: %v", err)
	}
	if graphBody.MessagingProduct != "whatsapp" || graphBody.To != customerWaID || graphBody.Type != "text" || graphBody.Text.Body != detail.Drafts[0].BodyText || graphBody.Context.MessageID != inboundMessageID {
		t.Fatalf("Graph send payload = %+v, does not represent the approved reply to the inbound message", graphBody)
	}

	var outboundCount int
	var outboundBody, deliveryState, providerMessageID, draftState string
	if err := f.Pool.QueryRow(ctx, `
		SELECT count(*), max(m.body_text), max(m.delivery_status), max(m.provider_message_id), max(d.status)
		FROM messages m
		JOIN drafts d ON d.sent_message_id=m.id AND d.org_id=m.org_id
		WHERE m.org_id=$1::uuid AND m.conversation_id=$2::uuid AND m.direction='outbound' AND m.client_request_id=$3::uuid`,
		orgID, conversationID, requestID).Scan(&outboundCount, &outboundBody, &deliveryState, &providerMessageID, &draftState); err != nil {
		t.Fatalf("load persisted send and draft outcome: %v", err)
	}
	if outboundCount != 1 || outboundBody != detail.Drafts[0].BodyText || deliveryState != "accepted_by_provider" || !strings.HasPrefix(providerMessageID, "wamid.e2e.") || draftState != "sent" {
		t.Fatalf("persisted outcome count=%d body=%q delivery=%q provider_id=%q draft=%q", outboundCount, outboundBody, deliveryState, providerMessageID, draftState)
	}
}
