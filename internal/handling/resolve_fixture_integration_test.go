//go:build integration

package handling

import (
	"context"
	"testing"

	"github.com/zyphrlabs/inquiry-agent/internal/agents"
	"github.com/zyphrlabs/inquiry-agent/internal/channels"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/dbtest"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

type resolveFixture struct {
	orgID, userID, accountID string
}

func newResolveFixture(t *testing.T, f *dbtest.Fixture) resolveFixture {
	t.Helper()
	ctx := context.Background()
	orgID, userID := ids.New(), ids.New()
	f.Exec(t, ctx, `INSERT INTO organizations(id,name,slug,status) VALUES($1::uuid,'Resolve test',$2,'active')`, orgID, "resolve-"+orgID)
	f.Exec(t, ctx, `INSERT INTO users(id,email,display_name) VALUES($1::uuid,$2,'Teammate')`, userID, userID+"@example.test")
	f.Exec(t, ctx, `INSERT INTO organization_memberships(org_id,user_id,role,status) VALUES($1::uuid,$2::uuid,'agent','active')`, orgID, userID)

	channelRepo, err := channels.NewPostgresRepository(f.DB.Querier(), f.DB)
	if err != nil {
		t.Fatal(err)
	}
	accountID, err := channelRepo.Create(ctx, orgID, channels.NewAccount{
		Channel: "email", Provider: "imap_smtp", Name: "Resolve email", Address: userID + "@example.test",
		Settings: []byte(`{"test":true}`), Capabilities: []byte(`{}`),
	})
	if err != nil {
		t.Fatal(err)
	}

	agentRepo, err := agents.NewPostgresRepository(f.DB.Querier(), f.DB)
	if err != nil {
		t.Fatal(err)
	}
	manager, err := agents.NewAgentManager(agentRepo)
	if err != nil {
		t.Fatal(err)
	}
	agent, err := manager.Create(ctx, orgID, userID, "Resolve agent", "Answer support questions.", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.Publish(ctx, orgID, agent.ID, userID, agent.Revision); err != nil {
		t.Fatal(err)
	}

	policyRepo, err := NewPolicyRepository(f.DB.Querier(), f.DB)
	if err != nil {
		t.Fatal(err)
	}
	policy, err := policyRepo.Create(ctx, orgID, userID, PolicyInput{
		Name: "Resolve handling", ResponseMode: "human", HandoffMessage: DefaultHandoffMessage, AgentID: &agent.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := policyRepo.AssignDefault(ctx, orgID, accountID, policy.ID, userID); err != nil {
		t.Fatal(err)
	}
	return resolveFixture{orgID: orgID, userID: userID, accountID: accountID}
}
