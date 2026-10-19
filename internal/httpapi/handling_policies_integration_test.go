//go:build integration

package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/handling"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/config"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/dbtest"
)

func TestIntegrationHandlingPoliciesOwnResponseModeAndReferenceReusableAgents(t *testing.T) {
	f := dbtest.New(t)
	cfg := config.Config{
		Mode: config.ModeDevelopment, BaseURL: "https://inquiry.test",
		Files: config.Files{Root: t.TempDir()}, LLM: integrationLLMConfig(),
	}
	server := newIntegrationServerWithAgentGenerator(t, f.DB, cfg, integrationAgentGenerator{})
	ts := httptest.NewServer(server.Handler())
	t.Cleanup(ts.Close)
	client := newClient(t, ts.URL)
	workspace := createAccountSession(t, client, uniqueEmail(t, "handling-owner"), "Owner")
	orgID := workspace.Workspaces[0].ID
	var channel channelCreatedResponse
	if status := client.do(http.MethodPost, "/api/channels?org="+orgID, map[string]any{
		"channel": "website", "name": "Shop inquiries", "settings": map[string]any{"allowed_origins": []string{"https://shop.example.test"}},
	}, &channel); status != http.StatusCreated {
		t.Fatalf("create channel status = %d", status)
	}

	var initial struct {
		Policies []handlingPolicyResponse `json:"policies"`
	}
	if status := client.do(http.MethodGet, "/api/handling-policies?org="+orgID, nil, &initial); status != http.StatusOK {
		t.Fatalf("list initial policies status = %d", status)
	}
	if len(initial.Policies) != 1 || initial.Policies[0].ResponseMode != "human" {
		t.Fatalf("new channel policies = %+v; want default human handling", initial.Policies)
	}
	var humanPolicy handlingPolicyResponse
	if status := client.do(http.MethodPost, "/api/handling-policies?org="+orgID, handlingPolicyInput{
		Name: "Human follow-up", ResponseMode: "human", HandoffMessage: handling.DefaultHandoffMessage,
	}, &humanPolicy); status != http.StatusCreated || humanPolicy.AgentID != nil {
		t.Fatalf("create human-only policy status=%d policy=%+v", status, humanPolicy)
	}

	var agent agentResponse
	if status := client.do(http.MethodPost, "/api/agents?org="+orgID, agentInput{
		Name: "Shop support", Instructions: "Be concise.", SafetyRules: "Never ask for passwords.",
	}, &agent); status != http.StatusCreated {
		t.Fatalf("create Agent status = %d", status)
	}
	if agent.Instructions != "Be concise." || agent.SafetyRules != "Never ask for passwords." {
		t.Fatalf("Agent response = %+v", agent)
	}
	var published struct {
		Version int64 `json:"version"`
	}
	if status := client.do(http.MethodPost, "/api/agents/"+agent.ID+"/publish?org="+orgID, map[string]int64{"expected_revision": agent.Revision}, &published); status != http.StatusCreated || published.Version != 1 {
		t.Fatalf("publish Agent status=%d version=%d", status, published.Version)
	}

	var policy handlingPolicyResponse
	if status := client.do(http.MethodPost, "/api/handling-policies?org="+orgID, handlingPolicyInput{
		Name: "AI support", ResponseMode: "draft_only", HandoffMessage: "A teammate will follow up.", AgentID: &agent.ID,
	}, &policy); status != http.StatusCreated {
		t.Fatalf("create AI policy status = %d", status)
	}
	if policy.ResponseMode != "draft_only" || policy.AgentID == nil || *policy.AgentID != agent.ID {
		t.Fatalf("Handling policy = %+v", policy)
	}
	if status := client.do(http.MethodPut, "/api/channels/"+channel.ID+"/handling-policy?org="+orgID, map[string]string{"policy_id": policy.ID}, nil); status != http.StatusNoContent {
		t.Fatalf("assign policy status = %d", status)
	}
	var secondChannel channelCreatedResponse
	if status := client.do(http.MethodPost, "/api/channels?org="+orgID, map[string]any{
		"channel": "website", "name": "Returns questions", "settings": map[string]any{"allowed_origins": []string{"https://returns.example.test"}},
	}, &secondChannel); status != http.StatusCreated {
		t.Fatalf("create second channel status = %d", status)
	}
	if status := client.do(http.MethodPut, "/api/channels/"+secondChannel.ID+"/handling-policy?org="+orgID, map[string]string{"policy_id": policy.ID}, nil); status != http.StatusNoContent {
		t.Fatalf("reuse policy on second channel status = %d", status)
	}

	var channels []channelResponse
	if status := client.do(http.MethodGet, "/api/channels?org="+orgID, nil, &channels); status != http.StatusOK {
		t.Fatalf("list channels status = %d", status)
	}
	if len(channels) != 2 {
		t.Fatalf("channels = %+v; want two channels", channels)
	}
	for _, item := range channels {
		if item.HandlingPolicyID != policy.ID || item.HandlingResponseMode != "draft_only" || item.HandlingAgentID == nil || *item.HandlingAgentID != agent.ID {
			t.Fatalf("reusable policy assignment = %+v", item)
		}
	}
	if status := client.do(http.MethodGet, "/api/assistant?org="+orgID, nil, nil); status != http.StatusNotFound {
		t.Fatalf("removed assistant settings route status = %d, want 404", status)
	}
}

func TestIntegrationHandlingPolicyCannotEnableAIWithoutModelConfiguration(t *testing.T) {
	f := dbtest.New(t)
	cfg := config.Config{Mode: config.ModeDevelopment, BaseURL: "https://inquiry.test", Files: config.Files{Root: t.TempDir()}}
	server := newIntegrationServer(t, f.DB, cfg)
	ts := httptest.NewServer(server.Handler())
	t.Cleanup(ts.Close)
	client := newClient(t, ts.URL)
	workspace := createAccountSession(t, client, uniqueEmail(t, "human-owner"), "Owner")
	orgID := workspace.Workspaces[0].ID
	var agent agentResponse
	if status := client.do(http.MethodPost, "/api/agents?org="+orgID, agentInput{Name: "Support", Instructions: ""}, &agent); status != http.StatusCreated {
		t.Fatalf("create Agent status = %d", status)
	}
	if status := client.do(http.MethodPost, "/api/handling-policies?org="+orgID, handlingPolicyInput{
		Name: "AI drafts", ResponseMode: "draft_only", HandoffMessage: handling.DefaultHandoffMessage, AgentID: &agent.ID,
	}, nil); status != http.StatusBadRequest {
		t.Fatalf("enable AI without model configuration status = %d, want 400", status)
	}
}

func TestIntegrationKnownAnswersAndPolicyRevisionsRoundTripWithPublishedAgent(t *testing.T) {
	f := dbtest.New(t)
	llm := integrationLLMConfig()
	llm.BaseURL = "https://api.openai.com/v1"
	llm.Model = "integration-test-model"
	llm.Timeout = time.Second
	llm.MaxInputTokens = 10000
	llm.MaxOutputTokens = 1000
	server := newIntegrationServer(t, f.DB, config.Config{Mode: config.ModeDevelopment, BaseURL: "https://inquiry.test", Files: config.Files{Root: t.TempDir()}, LLM: llm})
	ts := httptest.NewServer(server.Handler())
	t.Cleanup(ts.Close)
	client := newClient(t, ts.URL)
	session := createAccountSession(t, client, uniqueEmail(t, "fixed-owner"), "Owner")
	org := session.Workspaces[0].ID
	var agent agentResponse
	if status := client.do(http.MethodPost, "/api/agents?org="+org, agentInput{Name: "Fixed answer agent", Instructions: "Answer accurately."}, &agent); status != http.StatusCreated {
		t.Fatalf("create published-agent fixture: %d", status)
	}
	var published struct {
		Version int64 `json:"version"`
	}
	if status := client.do(http.MethodPost, "/api/agents/"+agent.ID+"/publish?org="+org, map[string]int64{"expected_revision": agent.Revision}, &published); status != http.StatusCreated || published.Version < 1 {
		t.Fatalf("publish agent fixture: status=%d version=%d", status, published.Version)
	}
	input := handlingPolicyInput{Name: "Fixed answers", ResponseMode: "safe_auto", HandoffMessage: handling.DefaultHandoffMessage, AgentID: &agent.ID, KnownAnswers: []handling.PolicyAnswer{{Name: "Hours", Phrases: []string{"When are you open?", "Opening hours"}, Reply: "We open at 9 am."}}}
	var saved handlingPolicyResponse
	if status := client.do(http.MethodPost, "/api/handling-policies?org="+org, input, &saved); status != http.StatusCreated {
		t.Fatalf("create fixed answers: %d", status)
	}
	if saved.AgentID == nil || *saved.AgentID != agent.ID || saved.Revision < 1 || len(saved.KnownAnswers) != 1 {
		t.Fatalf("invalid saved policy: %+v", saved)
	}
	input.ExpectedRevision = saved.Revision
	input.KnownAnswers[0].Reply = "We open at 10 am."
	var updated handlingPolicyResponse
	endpoint := "/api/handling-policies/" + saved.ID + "?org=" + org
	if status := client.do(http.MethodPut, endpoint, input, &updated); status != http.StatusOK {
		t.Fatalf("update fixed answers: %d", status)
	}
	if updated.Revision <= saved.Revision {
		t.Fatal("policy revision did not advance")
	}
	if status := client.do(http.MethodPut, endpoint, input, nil); status != http.StatusConflict {
		t.Fatalf("stale update: %d want 409", status)
	}
	var list struct {
		Policies []handlingPolicyResponse `json:"policies"`
	}
	if status := client.do(http.MethodGet, "/api/handling-policies?org="+org, nil, &list); status != http.StatusOK {
		t.Fatal(status)
	}
	found := false
	for _, policy := range list.Policies {
		if policy.ID == saved.ID {
			found = true
			if len(policy.KnownAnswers) != 1 || policy.KnownAnswers[0].Reply != "We open at 10 am." {
				t.Fatalf("roundtrip: %+v", policy)
			}
		}
	}
	if !found {
		t.Fatal("saved policy missing from list")
	}
	input.ExpectedRevision = updated.Revision
	input.KnownAnswers = append(input.KnownAnswers, handling.PolicyAnswer{Name: "Collision", Phrases: []string{" WHEN ARE YOU OPEN? "}, Reply: "A different answer"})
	if status := client.do(http.MethodPut, endpoint, input, nil); status != http.StatusBadRequest {
		t.Fatalf("ambiguous answer: %d want 400", status)
	}
}

func TestIntegrationSharedAgentEditsRejectStaleRevisions(t *testing.T) {
	f := dbtest.New(t)
	server := newIntegrationServer(t, f.DB, config.Config{Mode: config.ModeDevelopment, BaseURL: "https://inquiry.test", Files: config.Files{Root: t.TempDir()}})
	ts := httptest.NewServer(server.Handler())
	t.Cleanup(ts.Close)
	client := newClient(t, ts.URL)
	session := createAccountSession(t, client, uniqueEmail(t, "agent-owner"), "Owner")
	org := session.Workspaces[0].ID
	var created agentResponse
	if status := client.do(http.MethodPost, "/api/agents?org="+org, agentInput{Name: "Support", Instructions: "Original guidance"}, &created); status != http.StatusCreated || created.Revision != 1 {
		t.Fatalf("create: status=%d agent=%+v", status, created)
	}
	input := agentInput{Name: created.Name, Instructions: "New guidance", ExpectedRevision: created.Revision}
	var updated agentResponse
	path := "/api/agents/" + created.ID + "?org=" + org
	if status := client.do(http.MethodPut, path, input, &updated); status != http.StatusOK || updated.Revision != 2 {
		t.Fatalf("update: status=%d agent=%+v", status, updated)
	}
	input.Instructions = "Stale guidance"
	if status := client.do(http.MethodPut, path, input, nil); status != http.StatusConflict {
		t.Fatalf("stale update status=%d", status)
	}
	input.ExpectedRevision = 0
	if status := client.do(http.MethodPut, path, input, nil); status != http.StatusBadRequest {
		t.Fatalf("missing revision status=%d", status)
	}
	var current agentResponse
	if status := client.do(http.MethodGet, path, nil, &current); status != http.StatusOK || current.Instructions != "New guidance" {
		t.Fatalf("current: status=%d agent=%+v", status, current)
	}
}
