//go:build integration

package website

import (
	"context"
	"testing"

	"github.com/zyphrlabs/inquiry-agent/internal/agents"
	"github.com/zyphrlabs/inquiry-agent/internal/channels"
	"github.com/zyphrlabs/inquiry-agent/internal/contacts"
	"github.com/zyphrlabs/inquiry-agent/internal/conversations"
	"github.com/zyphrlabs/inquiry-agent/internal/handling"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/clock"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/dbtest"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
	"github.com/zyphrlabs/inquiry-agent/internal/presence"
)

const websiteTestOrigin = "https://support.example.test"

type websiteFixture struct {
	f                            *dbtest.Fixture
	orgID, accountID, reviewerID string
	service                      *WebsiteService
}

func newWebsiteFixture(t *testing.T) *websiteFixture {
	t.Helper()
	f := dbtest.New(t)
	ctx := context.Background()
	suffix, err := ids.RandomToken(8)
	if err != nil {
		t.Fatal(err)
	}
	orgID, accountID := ids.New(), ids.New()
	f.Exec(t, ctx, `INSERT INTO organizations(id,name,slug,status) VALUES($1::uuid,'Website integration',$2,'active')`, orgID, "website-"+suffix)
	reviewerID := ids.New()
	f.Exec(t, ctx, `INSERT INTO users(id,email,display_name) VALUES($1::uuid,$2,'Website reviewer')`, reviewerID, reviewerID+"@example.test")
	f.Exec(t, ctx, `INSERT INTO organization_memberships(org_id,user_id,role,status) VALUES($1::uuid,$2::uuid,'owner','active')`, orgID, reviewerID)
	channelRepo, err := channels.NewPostgresRepository(f.DB.Querier(), f.DB)
	if err != nil {
		t.Fatal(err)
	}
	accountID, err = channelRepo.Create(ctx, orgID, channels.NewAccount{
		Channel: "website", Provider: "website_api", Name: "Website integration", Address: "website-" + accountID,
		Settings: []byte(`{"allowed_origins":["` + websiteTestOrigin + `"]}`), Capabilities: []byte(`{}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	agentRepo, err := agents.NewPostgresRepository(f.DB.Querier(), f.DB)
	if err != nil {
		t.Fatal(err)
	}
	agentManager, err := agents.NewAgentManager(agentRepo)
	if err != nil {
		t.Fatal(err)
	}
	agent, err := agentManager.Create(ctx, orgID, reviewerID, "Website test Agent", "Answer support questions accurately.", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := agentManager.Publish(ctx, orgID, agent.ID, reviewerID, agent.Revision); err != nil {
		t.Fatal(err)
	}
	policyRepo, err := handling.NewPolicyRepository(f.DB.Querier(), f.DB)
	if err != nil {
		t.Fatal(err)
	}
	policy, err := policyRepo.Create(ctx, orgID, reviewerID, handling.PolicyInput{
		Name: "Website test handling", ResponseMode: "human", HandoffMessage: handling.DefaultHandoffMessage, AgentID: &agent.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := policyRepo.AssignDefault(ctx, orgID, accountID, policy.ID, reviewerID); err != nil {
		t.Fatal(err)
	}
	contactRepo, err := contacts.NewPostgresRepository(f.DB.Querier(), f.DB)
	if err != nil {
		t.Fatal(err)
	}
	contactService, err := contacts.NewService(contactRepo)
	if err != nil {
		t.Fatal(err)
	}
	presenceRepo, err := presence.NewPostgresRepository(f.DB.Querier())
	if err != nil {
		t.Fatal(err)
	}
	presenceService, err := presence.NewService(presenceRepo)
	if err != nil {
		t.Fatal(err)
	}
	captureRule, err := handling.NewContactCaptureRule(presenceService)
	if err != nil {
		t.Fatal(err)
	}
	service, err := NewService(f.DB.Querier(), f.DB, clock.Real{}, conversations.NewIngest(nil, 0, nil), contactService, captureRule)
	if err != nil {
		t.Fatal(err)
	}
	return &websiteFixture{f: f, orgID: orgID, accountID: accountID, reviewerID: reviewerID, service: service}
}

func (fx *websiteFixture) newSession(t *testing.T) WebsiteSession {
	t.Helper()
	session, err := fx.service.CreateSession(context.Background(), fx.accountID, websiteTestOrigin)
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	return session
}
