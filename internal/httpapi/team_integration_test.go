//go:build integration

package httpapi

import (
	"bytes"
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

	"github.com/zyphrlabs/inquiry-agent/internal/agents"
	"github.com/zyphrlabs/inquiry-agent/internal/app"
	"github.com/zyphrlabs/inquiry-agent/internal/contacts"
	"github.com/zyphrlabs/inquiry-agent/internal/identity"
	"github.com/zyphrlabs/inquiry-agent/internal/knowledge"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/config"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/dbtest"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/observability"
	"github.com/zyphrlabs/inquiry-agent/internal/runtime"
)

// apiClient is one browser session against the test server.
type apiClient struct {
	t      *testing.T
	base   string
	client *http.Client
	token  string
}

type integrationTokenVerifier struct{}

func (integrationTokenVerifier) VerifyToken(_ context.Context, token string) (identity.VerifiedToken, error) {
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return identity.VerifiedToken{}, identity.ErrInvalidToken
	}
	parts := strings.SplitN(string(raw), "\x00", 3)
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" {
		return identity.VerifiedToken{}, identity.ErrInvalidToken
	}
	return identity.VerifiedToken{Subject: parts[0], Email: parts[1], DisplayName: parts[2]}, nil
}

func newIntegrationServer(t *testing.T, database *db.DB, cfg config.Config) *Server {
	return newIntegrationServerWithAgentGenerator(t, database, cfg, nil)
}

func newIntegrationServerWithAgentGenerator(t *testing.T, database *db.DB, cfg config.Config, model runtime.Model) *Server {
	t.Helper()
	cfg.Auth = config.Auth{SupabaseURL: "https://supabase.test", SupabaseAnonKey: "test-anon-key"}
	logger := observability.NewLogger(observability.Options{Writer: io.Discard})
	dependencies, err := app.NewAPI(cfg, app.Dependencies{Database: database, Logger: logger, Model: model})
	if err != nil {
		t.Fatalf("app.NewAPI: %v", err)
	}
	server, err := New(dependencies)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	server.verifier = integrationTokenVerifier{}
	return server
}

func integrationLLMConfig() config.LLM {
	return config.LLM{Provider: config.ProviderOpenAI, APIKey: "integration-test-key", MaxInputTokens: 10000, MaxSteps: 8, Timeout: 20 * time.Second, RunTimeout: 85 * time.Second}
}

func newIntegrationUnansweredRecorder(t *testing.T, database *db.DB) agents.UnansweredQuestionRecorder {
	t.Helper()
	repository, err := knowledge.NewPostgresRepository(database.Querier(), database)
	if err != nil {
		t.Fatal(err)
	}
	search, err := knowledge.NewSearchService(repository)
	if err != nil {
		t.Fatal(err)
	}
	return search.RecordUnanswered
}

func newIntegrationAssistantTools(t *testing.T, database *db.DB, repository *agents.PostgresRepository) []runtime.Tool {
	t.Helper()
	contactRepo, err := contacts.NewPostgresRepository(database.Querier(), database)
	if err != nil {
		t.Fatal(err)
	}
	contactService, err := contacts.NewService(contactRepo)
	if err != nil {
		t.Fatal(err)
	}
	knowledgeRepository, err := knowledge.NewPostgresRepository(database.Querier(), database)
	if err != nil {
		t.Fatal(err)
	}
	search, err := knowledge.NewSearchService(knowledgeRepository)
	if err != nil {
		t.Fatal(err)
	}
	tools, err := runtime.NewRuntimeTools(repository, runtime.RuntimeServices{
		Contacts: runtime.ContactToolsFuncs{
			LookupFunc: func(ctx context.Context, org, conversation string) (json.RawMessage, error) {
				id, err := repository.ContactForConversation(ctx, org, conversation)
				if err != nil || id == "" {
					return json.RawMessage(`{"contact":null}`), err
				}
				item, err := contactService.Get(ctx, org, id)
				if err != nil {
					return nil, err
				}
				return json.Marshal(item)
			},
			UpdateFieldFunc: func(context.Context, string, string, string, string) error { return nil },
		},
		Leads: runtime.LeadToolsFunc(func(context.Context, string, string, runtime.LeadInput) (string, error) { return "Lead updated.", nil }),
		Knowledge: runtime.KnowledgeSearchFunc(func(ctx context.Context, org, query string) ([]runtime.KnowledgeFact, error) {
			chunks, err := search.Search(ctx, org, query)
			if err != nil {
				return nil, err
			}
			facts := make([]runtime.KnowledgeFact, 0, len(chunks))
			for _, chunk := range chunks {
				facts = append(facts, runtime.KnowledgeFact{ID: chunk.CitationID, Version: chunk.Version, Title: chunk.Title, Body: chunk.Snippet})
			}
			return facts, nil
		}),
	})
	if err != nil {
		t.Fatal(err)
	}
	return tools
}

type integrationAgentGenerator struct{}

func (integrationAgentGenerator) Respond(context.Context, []runtime.ModelMessage, []runtime.ToolDefinition) (runtime.ModelResponse, error) {
	return runtime.ModelResponse{Text: agentstest.Handoff()}, nil
}

func (c *apiClient) signInAs(email, name string) {
	c.t.Helper()
	c.token = base64.RawURLEncoding.EncodeToString([]byte(ids.New() + "\x00" + email + "\x00" + name))
}

func newTestServer(t *testing.T) string {
	t.Helper()
	f := dbtest.New(t)
	cfg := config.Config{Mode: config.ModeDevelopment, BaseURL: "https://inquiry.test", Files: config.Files{Root: t.TempDir()}}
	server := newIntegrationServer(t, f.DB, cfg)
	ts := httptest.NewServer(server.Handler())
	t.Cleanup(ts.Close)
	return ts.URL
}

func newClient(t *testing.T, base string) *apiClient {
	t.Helper()
	return &apiClient{t: t, base: base, client: &http.Client{}}
}

// do sends a JSON request and decodes a JSON response into out when non-nil.
func (c *apiClient) do(method, path string, body any, out any) int {
	c.t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			c.t.Fatalf("marshal: %v", err)
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, c.base+path, reader)
	if err != nil {
		c.t.Fatalf("request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	res, err := c.client.Do(req)
	if err != nil {
		c.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer res.Body.Close()
	if out != nil && res.StatusCode < 300 {
		if err := json.NewDecoder(res.Body).Decode(out); err != nil {
			c.t.Fatalf("decode %s %s: %v", method, path, err)
		}
	}
	return res.StatusCode
}

func createAccountSession(t *testing.T, client *apiClient, email, name string) sessionResponse {
	t.Helper()
	client.signInAs(email, name)
	var out sessionResponse
	if status := client.do(http.MethodPost, "/api/account/session", map[string]any{}, &out); status != http.StatusOK {
		t.Fatalf("account session status = %d", status)
	}
	return out
}

// unique returns prefix plus a random suffix for columns the schema keeps unique.
func unique(t *testing.T, prefix string) string {
	t.Helper()
	token, err := ids.RandomToken(8)
	if err != nil {
		t.Fatalf("RandomToken: %v", err)
	}
	return prefix + " " + token
}

func uniqueEmail(t *testing.T, prefix string) string {
	t.Helper()
	return strings.ReplaceAll(unique(t, prefix), " ", "-") + "@example.com"
}

func TestIntegrationTeamInviteFlow(t *testing.T) {
	base := newTestServer(t)
	owner := newClient(t, base)
	ownerSession := createAccountSession(t, owner, uniqueEmail(t, "owner"), "Owner")
	if len(ownerSession.Workspaces) != 1 || ownerSession.Workspaces[0].Role != "owner" || ownerSession.Workspaces[0].Name == "" {
		t.Fatalf("signup session = %+v, want one named workspace as owner", ownerSession)
	}
	org := ownerSession.Workspaces[0].ID
	scoped := func(path string) string { return path + "?org=" + org }

	var link inviteLinkCreatedResponse
	if status := owner.do("POST", scoped("/api/invite-links"), map[string]string{"role": "agent", "note": "Front desk"}, &link); status != http.StatusCreated {
		t.Fatalf("create invite link status = %d", status)
	}
	prefix := "https://inquiry.test" + joinPath
	if !strings.HasPrefix(link.URL, prefix) || link.Role != "agent" {
		t.Fatalf("invite link = %+v, want a join URL with the token in the fragment", link)
	}
	token := strings.TrimPrefix(link.URL, prefix)

	visitor := newClient(t, base)
	var preview invitationPreviewResponse
	if status := visitor.do("POST", "/api/invitations/preview", map[string]string{"token": token}, &preview); status != http.StatusOK {
		t.Fatalf("preview status = %d", status)
	}
	if preview.WorkspaceName != ownerSession.Workspaces[0].Name || preview.Role != "agent" {
		t.Fatalf("preview = %+v", preview)
	}

	agentSession := sessionResponse{}
	visitor.signInAs(uniqueEmail(t, "agent"), "Rahul")
	if status := visitor.do("POST", "/api/invitations/accept", map[string]string{"token": token}, &agentSession); status != http.StatusOK {
		t.Fatalf("invitation accept status = %d", status)
	}
	if len(agentSession.Workspaces) != 1 || agentSession.Workspaces[0].ID != org || agentSession.Workspaces[0].Role != "agent" {
		t.Fatalf("agent session = %+v, want the invited workspace as agent", agentSession)
	}

	// The link is single use.
	if status := newClient(t, base).do("POST", "/api/invitations/preview", map[string]string{"token": token}, nil); status != http.StatusGone {
		t.Fatalf("reused link preview status = %d, want 410", status)
	}

	// Agents work in the workspace but cannot manage who belongs to it.
	var agentTeam teamResponse
	if status := visitor.do("GET", scoped("/api/team"), nil, &agentTeam); status != http.StatusOK || agentTeam.CanManage || len(agentTeam.InviteLinks) != 0 {
		t.Fatalf("agent team = %+v (status %d), want read-only view without links", agentTeam, status)
	}
	if status := visitor.do("POST", scoped("/api/invite-links"), map[string]string{"role": "admin"}, nil); status != http.StatusForbidden {
		t.Fatalf("agent create link status = %d, want 403", status)
	}

	var ownerTeam teamResponse
	if status := owner.do("GET", scoped("/api/team"), nil, &ownerTeam); status != http.StatusOK || len(ownerTeam.Members) != 2 || !ownerTeam.CanManage {
		t.Fatalf("owner team = %+v (status %d), want two members and manage rights", ownerTeam, status)
	}

	agentID := agentSession.User.ID
	if status := owner.do("PATCH", scoped("/api/members/"+agentID), map[string]string{"role": "admin"}, nil); status != http.StatusNoContent {
		t.Fatalf("promote status = %d", status)
	}
	if status := owner.do("PATCH", scoped("/api/members/"+ownerSession.User.ID), map[string]string{"role": "agent"}, nil); status != http.StatusConflict {
		t.Fatalf("demote last owner status = %d, want 409", status)
	}
	if status := owner.do("DELETE", scoped("/api/members/"+agentID), nil, nil); status != http.StatusNoContent {
		t.Fatalf("remove member status = %d", status)
	}
	if status := visitor.do("GET", scoped("/api/team"), nil, nil); status != http.StatusForbidden {
		t.Fatalf("removed member team status = %d, want 403", status)
	}
}

func TestIntegrationTeamIsTenantScoped(t *testing.T) {
	base := newTestServer(t)
	alpha, beta := newClient(t, base), newClient(t, base)
	createAccountSession(t, alpha, uniqueEmail(t, "owner"), "Owner")
	betaSession := createAccountSession(t, beta, uniqueEmail(t, "owner"), "Owner")
	betaOrg := betaSession.Workspaces[0].ID

	if status := alpha.do("GET", "/api/team?org="+betaOrg, nil, nil); status != http.StatusForbidden {
		t.Fatalf("cross-tenant team status = %d, want 403", status)
	}
	if status := alpha.do("POST", "/api/invite-links?org="+betaOrg, map[string]string{"role": "owner"}, nil); status != http.StatusForbidden {
		t.Fatalf("cross-tenant invite status = %d, want 403", status)
	}
	if status := alpha.do("DELETE", "/api/members/"+betaSession.User.ID+"?org="+betaOrg, nil, nil); status != http.StatusForbidden {
		t.Fatalf("cross-tenant remove status = %d, want 403", status)
	}
	if status := newClient(t, base).do("POST", "/api/invitations/accept", map[string]string{"token": "x"}, nil); status != http.StatusUnauthorized {
		t.Fatalf("anonymous accept status = %d, want 401", status)
	}
}
