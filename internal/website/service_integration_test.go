//go:build integration

package website

import (
	"context"
	"crypto/sha256"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/zyphrlabs/inquiry-agent/internal/agents"
	"github.com/zyphrlabs/inquiry-agent/internal/handling"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/dbtest"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

func setWebsiteTestPolicy(t *testing.T, fx *websiteFixture, mode, handoff string) (string, string) {
	t.Helper()
	responseMode := mode
	if responseMode == "off" {
		responseMode = "human"
	}
	ctx := context.Background()
	repository, err := agents.NewPostgresRepository(fx.f.DB.Querier(), fx.f.DB)
	if err != nil {
		t.Fatal(err)
	}
	manager, err := agents.NewAgentManager(repository)
	if err != nil {
		t.Fatal(err)
	}
	var agentID string
	var revision int64
	lookupErr := fx.f.Pool.QueryRow(ctx, `SELECT id::text,revision FROM agents WHERE org_id=$1::uuid AND name='Website test Agent'`, fx.orgID).Scan(&agentID, &revision)
	var agent agents.AgentState
	if errors.Is(lookupErr, pgx.ErrNoRows) {
		agent, err = manager.Create(ctx, fx.orgID, "", "Website test Agent", "Answer support questions accurately.", "")
	} else if lookupErr != nil {
		t.Fatal(lookupErr)
	} else {
		agent, err = manager.Update(ctx, fx.orgID, agentID, "", revision, "Website test Agent", "Answer support questions accurately.", "")
	}
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.Publish(ctx, fx.orgID, agent.ID, "", agent.Revision); err != nil {
		t.Fatal(err)
	}
	policyRepo, err := handling.NewPolicyRepository(fx.f.DB.Querier(), fx.f.DB)
	if err != nil {
		t.Fatal(err)
	}
	policies, err := policyRepo.List(ctx, fx.orgID)
	if err != nil {
		t.Fatal(err)
	}
	policyInput := handling.PolicyInput{Name: "Website test handling", ResponseMode: responseMode, HandoffMessage: handoff, AgentID: &agent.ID}
	var policy handling.Policy
	for _, existing := range policies {
		if existing.Name == policyInput.Name {
			policyInput.ExpectedRevision = existing.Revision
			policy, err = policyRepo.Update(ctx, fx.orgID, existing.ID, fx.reviewerID, policyInput)
			break
		}
	}
	if policy.ID == "" {
		policy, err = policyRepo.Create(ctx, fx.orgID, fx.reviewerID, policyInput)
	}
	if err != nil {
		t.Fatal(err)
	}
	if err := policyRepo.AssignDefault(ctx, fx.orgID, fx.accountID, policy.ID, fx.reviewerID); err != nil {
		t.Fatal(err)
	}
	return policy.ID, agent.ID
}

func websiteAgentPolicySnapshot(t *testing.T, f *dbtest.Fixture, orgID, policyID, agentID, mode, handoff string) []byte {
	t.Helper()
	var snapshot []byte
	err := f.Pool.QueryRow(context.Background(), `SELECT jsonb_build_object('policy_id',$1::text,'agent_id',$2::text,'agent_version',v.version,'response_mode',$3::text,
		'instructions',v.instructions,'safety_rules',v.safety_rules,'handoff_message',$4::text)
		FROM agent_activations active JOIN agent_versions v ON v.org_id=active.org_id AND v.agent_id=active.agent_id AND v.version=active.version
		WHERE active.org_id=$5::uuid AND active.agent_id=$2::uuid ORDER BY active.activated_at DESC,active.id DESC LIMIT 1`, policyID, agentID, mode, handoff, orgID).Scan(&snapshot)
	if err != nil {
		t.Fatal(err)
	}
	return snapshot
}

func TestIntegrationWebsiteSessionsIsolateVisitorsAndIdempotentInbound(t *testing.T) {
	fx := newWebsiteFixture(t)
	ctx := context.Background()
	first, second := fx.newSession(t), fx.newSession(t)
	if first.ID == second.ID || first.ConversationID == second.ConversationID || first.Token == second.Token {
		t.Fatal("website sessions must have distinct tokens and conversations")
	}
	var storedHash []byte
	if err := fx.f.Pool.QueryRow(ctx, `SELECT token_hash FROM website_sessions WHERE id=$1::uuid`, first.ID).Scan(&storedHash); err != nil {
		t.Fatal(err)
	}
	if tokenHash := sha256.Sum256([]byte(first.Token)); len(storedHash) != len(tokenHash) || string(storedHash) != string(tokenHash[:]) {
		t.Fatal("website session table must contain only the SHA-256 token hash")
	}

	// A previously known email identity cannot be claimed by the anonymous
	// website session; website contacts are keyed only by a per-session ID.
	customerID := ids.New()
	fx.f.Exec(t, ctx, `INSERT INTO customers(id,org_id,display_name,source_channel) VALUES($1::uuid,$2::uuid,'Existing contact','manual')`, customerID, fx.orgID)
	fx.f.Exec(t, ctx, `INSERT INTO customer_identities(org_id,customer_id,kind,value,raw_value,channel,verified_by,verified_at) VALUES($1::uuid,$2::uuid,'email','visitor@example.test','visitor@example.test','manual','user',now())`, fx.orgID, customerID)
	var firstCustomerID, secondCustomerID string
	if err := fx.f.Pool.QueryRow(ctx, `SELECT customer_id::text FROM conversations WHERE id=$1::uuid`, first.ConversationID).Scan(&firstCustomerID); err != nil {
		t.Fatal(err)
	}
	if err := fx.f.Pool.QueryRow(ctx, `SELECT customer_id::text FROM conversations WHERE id=$1::uuid`, second.ConversationID).Scan(&secondCustomerID); err != nil {
		t.Fatal(err)
	}
	if firstCustomerID == customerID || secondCustomerID == customerID || firstCustomerID == secondCustomerID {
		t.Fatalf("website visitor contacts = (%s,%s), existing = %s", firstCustomerID, secondCustomerID, customerID)
	}

	requestID := ids.New()
	message, replayed, err := fx.service.PostMessage(ctx, first.Token, websiteTestOrigin, requestID, "  I need help with my order.  ")
	if err != nil || replayed || message.Direction != "inbound" || message.Body != "I need help with my order." {
		t.Fatalf("first PostMessage = (%+v,%v,%v)", message, replayed, err)
	}
	replay, replayed, err := fx.service.PostMessage(ctx, first.Token, websiteTestOrigin, requestID, "I need help with my order.")
	if err != nil || !replayed || replay.ID != message.ID {
		t.Fatalf("same-body replay = (%+v,%v,%v)", replay, replayed, err)
	}
	if _, _, err := fx.service.PostMessage(ctx, first.Token, websiteTestOrigin, requestID, "A different message"); !errors.Is(err, ErrWebsiteMessageConflict) {
		t.Fatalf("changed-body replay error = %v, want conflict", err)
	}
	firstPage, err := fx.service.ListMessages(ctx, first.Token, websiteTestOrigin, "", 20)
	if err != nil || len(firstPage.Messages) != 1 || firstPage.Messages[0].ID != message.ID {
		t.Fatalf("first visitor messages = (%+v,%v)", firstPage, err)
	}
	secondPage, err := fx.service.ListMessages(ctx, second.Token, websiteTestOrigin, "", 20)
	if err != nil || len(secondPage.Messages) != 0 {
		t.Fatalf("second visitor saw another session's messages: (%+v,%v)", secondPage, err)
	}

	fx.f.Exec(t, ctx, `UPDATE conversations SET status='resolved',resolved_at=now(),unread_count=0 WHERE id=$1::uuid`, first.ConversationID)
	if _, _, err := fx.service.PostMessage(ctx, first.Token, websiteTestOrigin, ids.New(), "A follow-up question"); err != nil {
		t.Fatal(err)
	}
	var status string
	var resolvedAt *time.Time
	var unread, count int
	if err := fx.f.Pool.QueryRow(ctx, `SELECT status,resolved_at,unread_count,message_count FROM conversations WHERE id=$1::uuid`, first.ConversationID).Scan(&status, &resolvedAt, &unread, &count); err != nil {
		t.Fatal(err)
	}
	if status != "open" || resolvedAt != nil || unread != 1 || count != 2 {
		t.Fatalf("new website inbound did not reopen conversation: status=%s resolved=%v unread=%d count=%d", status, resolvedAt, unread, count)
	}

	if err := fx.service.CheckOrigin(ctx, fx.accountID, "https://evil.example.test"); !errors.Is(err, ErrWebsiteOriginDenied) {
		t.Fatalf("unlisted origin error = %v, want denied", err)
	}
	fx.f.Exec(t, ctx, `UPDATE website_sessions SET expires_at=now()-interval '1 second' WHERE id=$1::uuid`, first.ID)
	if _, err := fx.service.ResolveSession(ctx, first.Token, websiteTestOrigin); !errors.Is(err, ErrWebsiteSessionInvalid) {
		t.Fatalf("expired session error = %v, want invalid", err)
	}
	if _, err := fx.service.ResolveSession(ctx, second.Token, websiteTestOrigin); err != nil {
		t.Fatalf("expiring one visitor session affected another: %v", err)
	}
}

func TestIntegrationWebsiteResumeKeepsOneFixedExpiryToken(t *testing.T) {
	fx := newWebsiteFixture(t)
	ctx := context.Background()
	initial := fx.newSession(t)
	results := make(chan WebsiteSession, 2)
	errs := make(chan error, 2)
	var group sync.WaitGroup
	for range 2 {
		group.Add(1)
		go func() {
			defer group.Done()
			session, err := fx.service.ResumeSession(ctx, fx.accountID, websiteTestOrigin, initial.Token)
			if err != nil {
				errs <- err
				return
			}
			results <- session
		}()
	}
	group.Wait()
	close(results)
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent resume: %v", err)
	}
	var resumed []WebsiteSession
	for session := range results {
		resumed = append(resumed, session)
	}
	if len(resumed) != 2 || resumed[0].ConversationID != initial.ConversationID || resumed[1].ConversationID != initial.ConversationID || resumed[0].Token != initial.Token || resumed[1].Token != initial.Token || !resumed[0].ExpiresAt.Equal(initial.ExpiresAt) || !resumed[1].ExpiresAt.Equal(initial.ExpiresAt) {
		t.Fatalf("concurrent tabs did not share one visitor: %+v", resumed)
	}
	for _, session := range resumed {
		if _, err := fx.service.ResolveSession(ctx, session.Token, websiteTestOrigin); err != nil {
			t.Fatalf("concurrent access session invalid: %v", err)
		}
	}
	var hashes [][]byte
	rows, err := fx.f.Pool.Query(ctx, `SELECT resume_hash FROM website_visitors WHERE id=(SELECT visitor_id FROM website_sessions WHERE id=$1::uuid)`, resumed[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var hash []byte
		if err := rows.Scan(&hash); err != nil {
			t.Fatal(err)
		}
		hashes = append(hashes, hash)
	}
	rows.Close()
	if len(hashes) != 1 || len(hashes[0]) != sha256.Size {
		t.Fatalf("resume credential was not stored as one hash: %d", len(hashes))
	}
	wrongOrigin, err := fx.service.ResumeSession(ctx, fx.accountID, "https://evil.example.test", resumed[0].Token)
	if err == nil || wrongOrigin.ID != "" {
		t.Fatalf("wrong-origin resume accepted: %+v %v", wrongOrigin, err)
	}
}
