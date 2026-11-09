//go:build integration

package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/zyphrlabs/inquiry-agent/internal/handling"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/config"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/dbtest"
)

func TestIntegrationAgentDraftPublishRollbackAndTenantAuthorization(t *testing.T) {
	f := dbtest.New(t)
	app := newIntegrationServerWithAgentGenerator(t, f.DB, config.Config{Mode: config.ModeDevelopment, Files: config.Files{Root: t.TempDir()}, LLM: integrationLLMConfig()}, integrationAgentGenerator{})
	ts := httptest.NewServer(app.Handler())
	t.Cleanup(ts.Close)
	owner := newClient(t, ts.URL)
	workspace := createAccountSession(t, owner, uniqueEmail(t, "studio-owner"), "Owner")
	org := workspace.Workspaces[0].ID
	var created agentResponse
	if status := owner.do(http.MethodPost, "/api/agents?org="+org, agentInput{Name: "Support", Instructions: "Be concise.", SafetyRules: "Never request passwords."}, &created); status != http.StatusCreated {
		t.Fatalf("create Agent: %d", status)
	}
	_, constraintErr := f.Pool.Exec(t.Context(), `INSERT INTO handling_policies(org_id,name,response_mode,handoff_message,agent_id)
		VALUES($1::uuid,'Unpublished Agent policy','draft_only',$2,$3::uuid)`, org, handling.DefaultHandoffMessage, created.ID)
	if !dbtest.IsPgCheckViolation(constraintErr) {
		t.Fatalf("database allowed a policy to select an unpublished Agent: %v", constraintErr)
	}
	var before, after int
	if err := f.Pool.QueryRow(t.Context(), `SELECT (SELECT count(*) FROM customers)+(SELECT count(*) FROM conversations)+(SELECT count(*) FROM messages)+(SELECT count(*) FROM drafts)`).Scan(&before); err != nil {
		t.Fatal(err)
	}
	var testResult struct {
		Reply    string `json:"reply"`
		Decision string `json:"decision"`
		Reason   string `json:"reason"`
	}
	if status := owner.do(http.MethodPost, "/api/agents/"+created.ID+"/test?org="+org, map[string]string{"message": "I need help."}, &testResult); status != http.StatusOK || testResult.Decision != "handoff" || testResult.Reason == "" {
		t.Fatalf("Agent scenario test status=%d result=%+v", status, testResult)
	}
	if err := f.Pool.QueryRow(t.Context(), `SELECT (SELECT count(*) FROM customers)+(SELECT count(*) FROM conversations)+(SELECT count(*) FROM messages)+(SELECT count(*) FROM drafts)`).Scan(&after); err != nil {
		t.Fatal(err)
	}
	if before != after {
		t.Fatalf("test scenario wrote customer/conversation data: before=%d after=%d", before, after)
	}
	if status := owner.do(http.MethodPost, "/api/handling-policies?org="+org, handlingPolicyInput{Name: "AI", ResponseMode: "draft_only", HandoffMessage: handling.DefaultHandoffMessage, AgentID: &created.ID}, nil); status != http.StatusBadRequest {
		t.Fatalf("unpublished Agent policy status=%d, want 400", status)
	}
	publish := func(revision int64, want int) {
		t.Helper()
		var result struct {
			Version int64 `json:"version"`
		}
		if status := owner.do(http.MethodPost, "/api/agents/"+created.ID+"/publish?org="+org, map[string]int64{"expected_revision": revision}, &result); status != http.StatusCreated || result.Version != int64(want) {
			t.Fatalf("publish status=%d result=%+v", status, result)
		}
	}
	publish(created.Revision, 1)
	var policy handlingPolicyResponse
	if status := owner.do(http.MethodPost, "/api/handling-policies?org="+org, handlingPolicyInput{Name: "AI", ResponseMode: "draft_only", HandoffMessage: handling.DefaultHandoffMessage, AgentID: &created.ID}, &policy); status != http.StatusCreated {
		t.Fatalf("create policy with published Agent: %d", status)
	}
	updatedInput := agentInput{ExpectedRevision: created.Revision, Name: "Support", Instructions: "Use a friendly tone.", SafetyRules: "Never request passwords."}
	var updated agentResponse
	if status := owner.do(http.MethodPut, "/api/agents/"+created.ID+"?org="+org, updatedInput, &updated); status != http.StatusOK {
		t.Fatalf("edit draft: %d", status)
	}
	if updated.ActiveVersion != 1 || updated.Instructions != "Use a friendly tone." {
		t.Fatalf("editing draft changed active version: %+v", updated)
	}
	if status := owner.do(http.MethodPost, "/api/agents/"+created.ID+"/publish?org="+org, map[string]int64{"expected_revision": created.Revision}, nil); status != http.StatusConflict {
		t.Fatalf("stale publish status=%d, want 409", status)
	}
	publish(updated.Revision, 2)
	var versions struct {
		Versions []agentVersion `json:"versions"`
	}
	if status := owner.do(http.MethodGet, "/api/agents/"+created.ID+"/versions?org="+org, nil, &versions); status != http.StatusOK || len(versions.Versions) != 2 {
		t.Fatalf("versions status=%d versions=%+v", status, versions)
	}
	if versions.Versions[1].Instructions != "Be concise." {
		t.Fatalf("version history was mutated: %+v", versions.Versions)
	}
	if status := owner.do(http.MethodPost, "/api/agents/"+created.ID+"/rollback?org="+org, map[string]int64{"version": 1}, nil); status != http.StatusCreated {
		t.Fatalf("rollback: %d", status)
	}
	var listed struct {
		Agents []agentResponse `json:"agents"`
	}
	if status := owner.do(http.MethodGet, "/api/agents?org="+org, nil, &listed); status != http.StatusOK || listed.Agents[0].ActiveVersion != 1 {
		t.Fatalf("rollback active version status=%d agents=%+v", status, listed)
	}
	outsider := newClient(t, ts.URL)
	outWorkspace := createAccountSession(t, outsider, uniqueEmail(t, "studio-outside"), "Outsider")
	if status := outsider.do(http.MethodGet, "/api/agents/"+created.ID+"?org="+outWorkspace.Workspaces[0].ID, nil, nil); status != http.StatusNotFound {
		t.Fatalf("cross-tenant Agent read status=%d", status)
	}
	agentClient := newClient(t, ts.URL)
	agentWorkspace := createAccountSession(t, agentClient, uniqueEmail(t, "studio-agent"), "Teammate")
	f.Exec(t, t.Context(), `INSERT INTO organization_memberships(org_id,user_id,role,status) VALUES($1::uuid,$2::uuid,'agent','active')`, org, agentWorkspace.User.ID)
	if status := agentClient.do(http.MethodPost, "/api/agents/"+created.ID+"/rollback?org="+org, map[string]int64{"version": 2}, nil); status != http.StatusForbidden {
		t.Fatalf("non-admin rollback status=%d, want 403", status)
	}
}
