//go:build integration

package agents

import (
	"context"
	"testing"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/dbtest"
)

func TestIntegrationRuntimeSnapshotFollowsImmutableActiveVersion(t *testing.T) {
	f := dbtest.New(t)
	ctx := context.Background()
	org := newAssistantTestOrganization(t, f, ctx)
	repository, err := NewPostgresRepository(f.DB.Querier(), f.DB)
	if err != nil {
		t.Fatal(err)
	}
	manager, err := NewAgentManager(repository)
	if err != nil {
		t.Fatal(err)
	}
	agent, err := manager.Create(ctx, org, "", "Runtime test", "Version one guidance", "Never ask for passwords.")
	if err != nil {
		t.Fatal(err)
	}
	version, err := manager.Publish(ctx, org, agent.ID, "", agent.Revision)
	if err != nil || version != 1 {
		t.Fatalf("publish version=%d err=%v", version, err)
	}
	draft, err := manager.Update(ctx, org, agent.ID, "", agent.Revision, agent.Name, "Draft guidance", agent.SafetyRules)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := manager.RuntimeSnapshot(ctx, org, agent.ID)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Version != 1 || snapshot.OrgID != org || snapshot.AgentID != agent.ID {
		t.Fatalf("unexpected runtime snapshot: %+v", snapshot)
	}
	active, err := manager.ActiveVersion(ctx, org, agent.ID)
	if err != nil || active.Instructions != "Version one guidance" {
		t.Fatalf("draft changed active snapshot %+v err=%v", active, err)
	}
	if _, err = manager.Publish(ctx, org, agent.ID, "", draft.Revision); err != nil {
		t.Fatal(err)
	}
	snapshot, err = manager.RuntimeSnapshot(ctx, org, agent.ID)
	if err != nil || snapshot.Version != 2 {
		t.Fatalf("runtime did not follow new activation: %+v err=%v", snapshot, err)
	}
}
