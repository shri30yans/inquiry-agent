//go:build integration

package scenarios

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"github.com/zyphrlabs/inquiry-agent/internal/agents/agentstest"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/accounts"
	"github.com/zyphrlabs/inquiry-agent/internal/agents"
	"github.com/zyphrlabs/inquiry-agent/internal/app"
	"github.com/zyphrlabs/inquiry-agent/internal/channels"
	"github.com/zyphrlabs/inquiry-agent/internal/delivery"
	"github.com/zyphrlabs/inquiry-agent/internal/handling"
	"github.com/zyphrlabs/inquiry-agent/internal/httpapi"
	"github.com/zyphrlabs/inquiry-agent/internal/identity"
	"github.com/zyphrlabs/inquiry-agent/internal/integrations/email"
	"github.com/zyphrlabs/inquiry-agent/internal/knowledge"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/clock"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/config"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/dbtest"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/observability"
	"github.com/zyphrlabs/inquiry-agent/internal/presence"
	"github.com/zyphrlabs/inquiry-agent/internal/runtime"
	"github.com/zyphrlabs/inquiry-agent/internal/website"
)

const scenarioOrigin = "https://scenario.example.test"

type scenarioModel struct {
	response  string
	calls     int
	toolCalls []runtime.ToolCall
}

type scopedAssistantRepository struct {
	agents.Repository
	orgID string
}

func (r scopedAssistantRepository) Pending(ctx context.Context, limit, attempts int) ([]runtime.Candidate, error) {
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

func (m *scenarioModel) Respond(context.Context, []runtime.ModelMessage, []runtime.ToolDefinition) (runtime.ModelResponse, error) {
	m.calls++
	if len(m.toolCalls) > 0 {
		calls := m.toolCalls
		m.toolCalls = nil
		return runtime.ModelResponse{ToolCalls: calls}, nil
	}
	return runtime.ModelResponse{Text: m.response}, nil
}

type scenarioVerifier struct{}

func (scenarioVerifier) VerifyToken(_ context.Context, token string) (identity.VerifiedToken, error) {
	parts := strings.Split(token, ":")
	if len(parts) != 2 || parts[0] == "" {
		return identity.VerifiedToken{}, identity.ErrInvalidToken
	}
	return identity.VerifiedToken{Subject: parts[0], Email: parts[0] + "@example.test", DisplayName: parts[1]}, nil
}

// toggleVerifier approves every claim until reject is set, then rejects them
// with that note, so a scenario can show a failed second check.
type toggleVerifier struct{ reject string }

func (v *toggleVerifier) Verify(_ context.Context, _ string, claims []agents.VerifyClaim) (agents.Verification, error) {
	results := make([]agents.ClaimVerdict, 0, len(claims))
	for _, claim := range claims {
		results = append(results, agents.ClaimVerdict{Index: claim.Index, Supported: v.reject == "", Note: v.reject})
	}
	return agents.Verification{Results: results}, nil
}

type scenarioFixture struct {
	verifier                                             *toggleVerifier
	db                                                   *dbtest.Fixture
	api                                                  app.API
	server                                               *httptest.Server
	org, actor, channel, authToken, knowledgeID, agentID string
	origin                                               string
	model                                                *scenarioModel
}

func newScenario(t *testing.T) *scenarioFixture {
	t.Helper()
	f := dbtest.New(t)
	ctx := context.Background()
	model := &scenarioModel{response: agentstest.Reply("answer", agentstest.Courtesy("I can help with that."))}
	cfg := config.Config{Mode: config.ModeDevelopment, EncryptionKey: base64.StdEncoding.EncodeToString(make([]byte, 32)), Files: config.Files{Root: t.TempDir()}, LLM: config.LLM{Provider: config.ProviderOpenAI, APIKey: "fake-runtime", MaxInputTokens: 10000, MaxSteps: 8, Timeout: 20 * time.Second, RunTimeout: 85 * time.Second}, Auth: config.Auth{SupabaseURL: "https://supabase.test", SupabaseAnonKey: "scenario-anon-key"}}
	api, err := app.NewAPI(cfg, app.Dependencies{Database: f.DB, Logger: observability.NewLogger(observability.Options{}), Model: model})
	if err != nil {
		t.Fatalf("app.NewAPI: %v", err)
	}
	api.Verifier = scenarioVerifier{}
	generatedID := strings.ReplaceAll(ids.New(), "-", "")
	subject := "scenario-" + generatedID[len(generatedID)-12:]
	slug := "scenario-" + generatedID[len(generatedID)-12:]
	owner, err := api.Accounts.CreateOrganization(ctx, accounts.SystemActor("scenario-fixture"), accounts.NewOrganizationInput{Name: "Scenario workspace", Slug: slug, Timezone: "UTC", OwnerEmail: subject + "@example.test", OwnerDisplayName: "Scenario owner", OwnerAuthSubject: subject})
	if err != nil {
		t.Fatalf("create workspace: %v", err)
	}
	org, actor := owner.Organization.ID, owner.Owner.ID
	principal, err := api.Accounts.Principal(ctx, actor)
	if err != nil {
		t.Fatalf("load workspace owner: %v", err)
	}
	if _, err := api.Accounts.SetOrganizationStatus(ctx, principal, org, accounts.OrgStatusActive); err != nil {
		t.Fatalf("activate workspace: %v", err)
	}
	if err := api.Presence.SetStatus(ctx, org, actor, presence.Available); err != nil {
		t.Fatalf("set scenario teammate available: %v", err)
	}
	if err := api.Presence.Heartbeat(ctx, org, actor); err != nil {
		t.Fatalf("record scenario teammate heartbeat: %v", err)
	}
	assistantRepository, err := agents.NewPostgresRepository(f.DB.Querier(), f.DB)
	if err != nil {
		t.Fatalf("create assistant repository: %v", err)
	}
	tools, knowledgeSearch, err := app.NewAgentToolDependencies(f.DB, assistantRepository, api.Website, api.OutboundEvents)
	if err != nil {
		t.Fatalf("create assistant tools: %v", err)
	}
	verifier := &toggleVerifier{}
	api.AgentTester, err = agents.New(scopedAssistantRepository{Repository: assistantRepository, orgID: org}, model, verifier, cfg.LLM.MaxInputTokens, runtime.DefaultLoopConfig(), nil, knowledgeSearch.RecordUnanswered, tools...)
	if err != nil {
		t.Fatalf("create scoped assistant service: %v", err)
	}
	settings, err := website.NormalizeWebsiteSettings([]byte(`{"allowed_origins":["`+scenarioOrigin+`"]}`), false)
	if err != nil {
		t.Fatalf("normalize website settings: %v", err)
	}
	channel, err := api.ChannelRepo.Create(ctx, org, channels.NewAccount{Channel: "website", Provider: "website_api", Name: "Scenario website", Address: "website-" + ids.New(), Settings: settings, Capabilities: json.RawMessage(`{}`)})
	if err != nil {
		t.Fatalf("create website: %v", err)
	}
	agent, err := api.AgentManager.Create(ctx, org, actor, "Scenario Agent", "Answer using approved knowledge and ask for missing quote information.", "", nil)
	if err != nil {
		t.Fatalf("create Agent: %v", err)
	}
	if _, err := api.AgentManager.Publish(ctx, org, agent.ID, actor, agent.Revision); err != nil {
		t.Fatalf("publish Agent: %v", err)
	}
	item, err := api.KnowledgeRepo.Create(ctx, org, actor, knowledge.Input{Kind: "faq", Title: "Quote requests", Body: "Quotes require product, quantity, and a contact email.", Tags: []string{}})
	if err != nil {
		t.Fatalf("create knowledge entry: %v", err)
	}
	if err := api.KnowledgeRepo.Publish(ctx, org, item, actor); err != nil {
		t.Fatalf("publish knowledge entry: %v", err)
	}
	policy, err := api.HandlingRepo.Create(ctx, org, actor, handling.PolicyInput{Name: "Scenario handling", ResponseMode: "safe_auto", HandoffMessage: "A teammate will follow up.", AgentID: &agent.ID})
	if err != nil {
		t.Fatalf("create handling policy: %v", err)
	}
	if err := api.HandlingRepo.AssignDefault(ctx, org, channel, policy.ID, actor); err != nil {
		t.Fatalf("assign handling policy: %v", err)
	}
	h, err := httpapi.New(api)
	if err != nil {
		t.Fatalf("httpapi.New: %v", err)
	}
	ts := httptest.NewServer(h.Handler())
	t.Cleanup(ts.Close)
	return &scenarioFixture{verifier: verifier, db: f, api: api, server: ts, org: org, actor: actor, authToken: subject + ":ScenarioOwner", channel: channel, origin: scenarioOrigin, model: model, knowledgeID: item, agentID: agent.ID}
}

func (f *scenarioFixture) sendAutomaticReplies(t *testing.T) int {
	t.Helper()
	sender, err := delivery.NewAutomaticReplySender(f.db.DB.Querier(), f.db.DB, handling.NewPostgresAutomaticReplyPolicy(), f.api.OutboundEvents, f.api.Box, email.Deps{Clock: clock.Real{}}, nil)
	if err != nil {
		t.Fatalf("create automatic reply sender: %v", err)
	}
	sent, err := sender.SendPending(context.Background(), 10)
	if err != nil {
		t.Fatalf("send automatic replies: %v", err)
	}
	return sent
}

func (f *scenarioFixture) websiteCall(t *testing.T, method, path, token string, body any, out any) int {
	t.Helper()
	var reader *strings.Reader
	if body == nil {
		reader = strings.NewReader("")
	} else {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = strings.NewReader(string(b))
	}
	req, err := http.NewRequest(method, f.server.URL+"/public/v1/websites/"+f.channel+path, reader)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Origin", f.origin)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if out != nil && res.StatusCode < 300 {
		if err := json.Unmarshal(raw, out); err != nil {
			t.Fatalf("decode response: %v", err)
		}
	}
	if res.StatusCode >= 300 {
		t.Logf("%s %s returned %d: %s", method, path, res.StatusCode, raw)
	}
	return res.StatusCode
}

func (f *scenarioFixture) newSession(t *testing.T) website.WebsiteSession {
	t.Helper()
	var session website.WebsiteSession
	if code := f.websiteCall(t, http.MethodPost, "/sessions", "", map[string]any{}, &session); code != http.StatusCreated {
		t.Fatalf("create session: %d", code)
	}
	return session
}

func (f *scenarioFixture) inbound(t *testing.T, session website.WebsiteSession, requestID, body string) website.WebsiteMessage {
	t.Helper()
	var msg website.WebsiteMessage
	code := f.websiteCall(t, http.MethodPost, "/messages", session.Token, map[string]string{"client_request_id": requestID, "body": body}, &msg)
	if code != http.StatusCreated {
		t.Fatalf("post inbound: %d", code)
	}
	return msg
}

func (f *scenarioFixture) history(t *testing.T, session website.WebsiteSession) website.WebsiteMessagePage {
	t.Helper()
	var page website.WebsiteMessagePage
	if code := f.websiteCall(t, http.MethodGet, "/messages", session.Token, nil, &page); code != http.StatusOK {
		t.Fatalf("get history: %d", code)
	}
	return page
}

func (f *scenarioFixture) adminCall(t *testing.T, method, path string, body any, out any) int {
	t.Helper()
	var reader *strings.Reader
	if body == nil {
		reader = strings.NewReader("")
	} else {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = strings.NewReader(string(raw))
	}
	if strings.Contains(path, "?") {
		path += "&org=" + f.org
	} else {
		path += "?org=" + f.org
	}
	req, err := http.NewRequest(method, f.server.URL+path, reader)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+f.authToken)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if out != nil && res.StatusCode < 300 {
		if err := json.Unmarshal(raw, out); err != nil {
			t.Fatalf("decode admin response: %v", err)
		}
	}
	if res.StatusCode >= 300 {
		t.Logf("admin %s %s returned %d: %s", method, path, res.StatusCode, raw)
	}
	return res.StatusCode
}

var _ = agents.Suggestion{}
