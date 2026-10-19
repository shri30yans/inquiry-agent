//go:build integration

package agents

import (
	"context"
	"errors"
	"github.com/zyphrlabs/inquiry-agent/internal/runtime"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/dbtest"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

func TestIntegrationPendingUsesPerChannelAssistantModes(t *testing.T) {
	f := dbtest.New(t)
	ctx := context.Background()
	orgID := newAssistantTestOrganization(t, f, ctx)
	emailConversation := newAssistantTestConversationID(t, f, ctx, orgID, "email")
	whatsAppConversation := newAssistantTestConversationID(t, f, ctx, orgID, "whatsapp")
	emailMessage := newAssistantTestInbound(t, f, ctx, orgID, emailConversation, "email")
	whatsAppMessage := newAssistantTestInbound(t, f, ctx, orgID, whatsAppConversation, "whatsapp")
	setAssistantTestPolicy(t, f, ctx, orgID, "email", "draft_only", "Email guidance", "Email handoff")
	setAssistantTestPolicy(t, f, ctx, orgID, "whatsapp", "safe_auto", "WhatsApp guidance", "WhatsApp handoff")

	repository, err := NewPostgresRepository(f.DB.Querier(), f.DB)
	if err != nil {
		t.Fatal(err)
	}
	candidates, err := repository.Pending(ctx, 1000, MaxDraftAttempts)
	if err != nil {
		t.Fatal(err)
	}
	candidates = assistantCandidatesForOrg(candidates, orgID)
	if len(candidates) != 2 {
		t.Fatalf("pending candidates = %d, want two enabled channel candidates", len(candidates))
	}
	byMessage := make(map[string]runtime.Candidate, len(candidates))
	for _, candidate := range candidates {
		byMessage[candidate.MessageID] = candidate
	}
	if got := byMessage[emailMessage]; got.Channel != "email" || got.ResponseMode != "draft_only" || got.AgentGuidance != "Email guidance" || got.HandoffMessage != "Email handoff" {
		t.Errorf("email candidate = %+v, want email settings", got)
	}
	if got := byMessage[whatsAppMessage]; got.Channel != "whatsapp" || got.ResponseMode != "safe_auto" || got.AgentGuidance != "WhatsApp guidance" || got.HandoffMessage != "WhatsApp handoff" {
		t.Errorf("WhatsApp candidate = %+v, want WhatsApp settings", got)
	}
	setAssistantTestPolicy(t, f, ctx, orgID, "email", "off", "Email guidance", "Email handoff")
	candidates, err = repository.Pending(ctx, 1000, MaxDraftAttempts)
	if err != nil {
		t.Fatal(err)
	}
	candidates = assistantCandidatesForOrg(candidates, orgID)
	if len(candidates) != 1 || candidates[0].MessageID != whatsAppMessage {
		t.Fatalf("pending after email mode off = %+v, want WhatsApp candidate only", candidates)
	}
	setAssistantTestPolicy(t, f, ctx, orgID, "whatsapp", "off", "WhatsApp guidance", "WhatsApp handoff")
}

func TestIntegrationSafeAutoSkipsAutomatedAndListEmail(t *testing.T) {
	f := dbtest.New(t)
	ctx := context.Background()
	orgID := newAssistantTestOrganization(t, f, ctx)
	automatedConversation := newAssistantTestConversationID(t, f, ctx, orgID, "email")
	customerConversation := newAssistantTestConversationID(t, f, ctx, orgID, "email")
	automatedMessage := newAssistantTestInbound(t, f, ctx, orgID, automatedConversation, "email")
	customerMessage := newAssistantTestInbound(t, f, ctx, orgID, customerConversation, "email")
	f.Exec(t, ctx, `UPDATE messages SET headers='{"Auto-Submitted":"auto-generated"}'::jsonb WHERE id=$1::uuid`, automatedMessage)
	setAssistantTestPolicy(t, f, ctx, orgID, "email", "safe_auto", "", defaultAssistantTestHandoff)

	repository, err := NewPostgresRepository(f.DB.Querier(), f.DB)
	if err != nil {
		t.Fatal(err)
	}
	candidates, err := repository.Pending(ctx, 1000, MaxDraftAttempts)
	if err != nil {
		t.Fatal(err)
	}
	candidates = assistantCandidatesForOrg(candidates, orgID)
	if len(candidates) != 1 || candidates[0].MessageID != customerMessage {
		t.Fatalf("safe-auto pending messages = %+v, want only the customer email", candidates)
	}
	setAssistantTestPolicy(t, f, ctx, orgID, "email", "off", "", defaultAssistantTestHandoff)
}

func TestIntegrationSaveDraftRejectsStaleConversationAndSettings(t *testing.T) {
	f := dbtest.New(t)
	ctx := context.Background()
	orgID := newAssistantTestOrganization(t, f, ctx)
	conversationIDs := []string{
		newAssistantTestConversationID(t, f, ctx, orgID, "email"),
		newAssistantTestConversationID(t, f, ctx, orgID, "whatsapp"),
		newAssistantTestConversationID(t, f, ctx, orgID, "email"),
	}
	setAssistantTestPolicy(t, f, ctx, orgID, "email", "draft_only", "Email guidance", "Email handoff")
	setAssistantTestPolicy(t, f, ctx, orgID, "whatsapp", "safe_auto", "WhatsApp guidance", "WhatsApp handoff")
	messageIDs := []string{
		newAssistantTestInbound(t, f, ctx, orgID, conversationIDs[0], "email"),
		newAssistantTestInbound(t, f, ctx, orgID, conversationIDs[1], "whatsapp"),
		newAssistantTestInbound(t, f, ctx, orgID, conversationIDs[2], "email"),
	}
	repository, err := NewPostgresRepository(f.DB.Querier(), f.DB)
	if err != nil {
		t.Fatal(err)
	}
	candidates, err := repository.Pending(ctx, 1000, MaxDraftAttempts)
	if err != nil {
		t.Fatal(err)
	}
	candidates = assistantCandidatesForOrg(candidates, orgID)
	if len(candidates) != 3 {
		t.Fatalf("pending candidates = %d, want three", len(candidates))
	}
	byMessage := make(map[string]runtime.Candidate, len(candidates))
	for _, candidate := range candidates {
		byMessage[candidate.MessageID] = candidate
	}

	// A newer customer message arriving during model generation invalidates the
	// candidate, even though its original source message still exists.
	f.Exec(t, ctx, `INSERT INTO messages(org_id,conversation_id,account_id,direction,channel,body_text,sent_at)
		SELECT $1::uuid,$2::uuid,account_id,'inbound','email','newer question',now()+interval '1 second'
		FROM conversations WHERE id=$2::uuid`, orgID, conversationIDs[0])
	if saved, err := repository.SaveDraft(ctx, byMessage[messageIDs[0]], assistantTestOutcome()); err != nil || saved {
		t.Fatalf("save after newer inbound = (%v,%v), want false without error", saved, err)
	}

	// Human takeover during generation invalidates the response too.
	f.Exec(t, ctx, `UPDATE conversations SET human_takeover=true WHERE id=$1::uuid`, conversationIDs[1])
	if saved, err := repository.SaveDraft(ctx, byMessage[messageIDs[1]], assistantTestOutcome()); err != nil || saved {
		t.Fatalf("save after human takeover = (%v,%v), want false without error", saved, err)
	}

	// A channel mode change invalidates the candidate. The settings snapshot
	// must still match the one used to construct the prompt.
	setAssistantTestPolicy(t, f, ctx, orgID, "email", "off", "Email guidance", "Email handoff")
	if saved, err := repository.SaveDraft(ctx, byMessage[messageIDs[2]], assistantTestOutcome()); err != nil || saved {
		t.Fatalf("save after assistant mode change = (%v,%v), want false without error", saved, err)
	}
	var count int
	if err := f.Pool.QueryRow(ctx, `SELECT count(*) FROM drafts WHERE org_id=$1::uuid`, orgID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("persisted drafts = %d, want none", count)
	}
	f.Exec(t, ctx, `UPDATE handling_policies SET response_mode='human' WHERE org_id=$1::uuid`, orgID)
}

func TestIntegrationSaveDraftQueuesOnlySafeAutoEligibleActions(t *testing.T) {
	f := dbtest.New(t)
	ctx := context.Background()
	orgID := newAssistantTestOrganization(t, f, ctx)
	answerConversation := newAssistantTestConversationID(t, f, ctx, orgID, "email")
	handoffConversation := newAssistantTestConversationID(t, f, ctx, orgID, "whatsapp")
	setAssistantTestPolicy(t, f, ctx, orgID, "email", "safe_auto", "Email guidance", "Email handoff")
	setAssistantTestPolicy(t, f, ctx, orgID, "whatsapp", "safe_auto", "WhatsApp guidance", "Configured WhatsApp handoff")
	answerMessage := newAssistantTestInbound(t, f, ctx, orgID, answerConversation, "email")
	handoffMessage := newAssistantTestInbound(t, f, ctx, orgID, handoffConversation, "whatsapp")
	repository, err := NewPostgresRepository(f.DB.Querier(), f.DB)
	if err != nil {
		t.Fatal(err)
	}
	candidates, err := repository.Pending(ctx, 1000, MaxDraftAttempts)
	if err != nil {
		t.Fatal(err)
	}
	candidates = assistantCandidatesForOrg(candidates, orgID)
	byMessage := make(map[string]runtime.Candidate, len(candidates))
	for _, candidate := range candidates {
		byMessage[candidate.MessageID] = candidate
	}
	if len(candidates) != 2 {
		t.Fatalf("pending candidates = %d, want two", len(candidates))
	}

	const answerText = "Our hours are 9 to 5."
	answer := Outcome{
		Proposal:    Suggestion{ReplyIntent: "answer", Confidence: 0.01, Unanswered: []string{}, Segments: []Segment{{Kind: SegmentFact, Text: answerText, EntryID: "published-fact", Quote: answerText}}},
		Retrieved:   []runtime.KnowledgeFact{{ID: "published-fact", Version: 1, Body: answerText}},
		Disposition: Disposition{Intent: "answer", Body: answerText, State: "queued", RequestID: ids.New()},
	}
	if saved, err := repository.SaveDraft(ctx, byMessage[answerMessage], answer); err != nil || !saved {
		t.Fatalf("save grounded answer = (%v,%v), want inserted draft", saved, err)
	}
	handoff := Outcome{
		Proposal:    Suggestion{ReplyIntent: "team_followup", Confidence: 1, Unanswered: []string{}},
		Disposition: Disposition{Intent: "team_followup", Body: "Configured WhatsApp handoff", State: "queued", RequestID: ids.New()},
	}
	if saved, err := repository.SaveDraft(ctx, byMessage[handoffMessage], handoff); err != nil || !saved {
		t.Fatalf("save handoff = (%v,%v), want inserted draft", saved, err)
	}
	var answerIntent, answerState, answerBody string
	var answerRequestID string
	if err := f.Pool.QueryRow(ctx, `SELECT reply_intent,auto_reply_state,body_text,COALESCE(auto_request_id::text,'') FROM drafts WHERE source_message_id=$1::uuid`, answerMessage).Scan(&answerIntent, &answerState, &answerBody, &answerRequestID); err != nil {
		t.Fatal(err)
	}
	if answerIntent != "answer" || answerState != "queued" || answerBody != answerText || answerRequestID == "" {
		t.Fatalf("grounded answer persistence = intent:%q state:%q body:%q request:%v", answerIntent, answerState, answerBody, answerRequestID)
	}
	var handoffIntent, handoffState, handoffBody string
	var handoffRequestID string
	if err := f.Pool.QueryRow(ctx, `SELECT reply_intent,auto_reply_state,body_text,COALESCE(auto_request_id::text,'') FROM drafts WHERE source_message_id=$1::uuid`, handoffMessage).Scan(&handoffIntent, &handoffState, &handoffBody, &handoffRequestID); err != nil {
		t.Fatal(err)
	}
	if handoffIntent != "team_followup" || handoffState != "queued" || handoffBody != "Configured WhatsApp handoff" || handoffRequestID == "" {
		t.Fatalf("handoff persistence = intent:%q state:%q body:%q request:%v", handoffIntent, handoffState, handoffBody, handoffRequestID)
	}
	// Leave no sendable work behind for other integration tests sharing the
	// disposable database.
	f.Exec(t, ctx, `UPDATE drafts SET auto_reply_state='skipped' WHERE source_message_id IN ($1::uuid,$2::uuid)`, answerMessage, handoffMessage)
	setAssistantTestPolicy(t, f, ctx, orgID, "email", "off", "Email guidance", "Email handoff")
	setAssistantTestPolicy(t, f, ctx, orgID, "whatsapp", "off", "WhatsApp guidance", "Configured WhatsApp handoff")
}

func newAssistantTestOrganization(t *testing.T, f *dbtest.Fixture, ctx context.Context) string {
	t.Helper()
	id := ids.New()
	f.Exec(t, ctx, `INSERT INTO organizations(id,name,slug,status) VALUES($1::uuid,'Assistant integration','assistant-' || replace($2::text,'-',''),'active')`, id, ids.New())
	t.Cleanup(func() {
		f.Exec(t, context.Background(), `UPDATE handling_policies SET response_mode='human' WHERE org_id=$1::uuid`, id)
	})
	return id
}

const defaultAssistantTestHandoff = "I’m checking with our team and will get back to you."

func setAssistantTestPolicy(t *testing.T, f *dbtest.Fixture, ctx context.Context, orgID, channel, mode, instructions, handoff string) string {
	t.Helper()
	if instructions == "" {
		instructions = "Answer support questions accurately."
	}
	responseMode := mode
	if responseMode == "off" {
		responseMode = "human"
	}
	repository, err := NewPostgresRepository(f.DB.Querier(), f.DB)
	if err != nil {
		t.Fatal(err)
	}
	manager, err := NewAgentManager(repository)
	if err != nil {
		t.Fatal(err)
	}
	name := strings.ToUpper(channel[:1]) + channel[1:] + " Test Agent"
	var agentID string
	var revision int64
	lookupErr := f.Pool.QueryRow(ctx, `SELECT id::text,revision FROM agents WHERE org_id=$1::uuid AND name=$2`, orgID, name).Scan(&agentID, &revision)
	var agent AgentState
	if errors.Is(lookupErr, pgx.ErrNoRows) {
		agent, err = manager.Create(ctx, orgID, "", name, instructions, "")
	} else if lookupErr != nil {
		t.Fatalf("find test Agent: %v", lookupErr)
	} else {
		agent, err = manager.Update(ctx, orgID, agentID, "", revision, name, instructions, "")
	}
	if err != nil {
		t.Fatalf("save test Agent draft: %v", err)
	}
	agentID = agent.ID
	if _, err := manager.Publish(ctx, orgID, agent.ID, "", agent.Revision); err != nil {
		t.Fatalf("publish test Agent: %v", err)
	}
	var policyID string
	if err := f.Pool.QueryRow(ctx, `INSERT INTO handling_policies(org_id,name,response_mode,handoff_message,agent_id)
		VALUES($1::uuid,initcap($2::text) || ' test handling',$3,$4,$5::uuid)
		ON CONFLICT(org_id,name) DO UPDATE SET response_mode=EXCLUDED.response_mode,handoff_message=EXCLUDED.handoff_message,agent_id=EXCLUDED.agent_id
		RETURNING id::text`, orgID, channel, responseMode, handoff, agentID).Scan(&policyID); err != nil {
		t.Fatalf("upsert test Handling policy: %v", err)
	}
	assignmentTx, err := f.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer assignmentTx.Rollback(ctx)
	if _, err := assignmentTx.Exec(ctx, `UPDATE channel_policy_assignments assignment SET is_default=false
		FROM channel_accounts ca
		WHERE assignment.channel_account_id=ca.id AND assignment.org_id=ca.org_id
		  AND ca.org_id=$1::uuid AND ca.channel=$2 AND assignment.is_default`, orgID, channel); err != nil {
		t.Fatalf("clear test default policy: %v", err)
	}
	if _, err := assignmentTx.Exec(ctx, `INSERT INTO channel_policy_assignments(org_id,channel_account_id,handling_policy_id,is_default)
		SELECT org_id,id,$3::uuid,true FROM channel_accounts WHERE org_id=$1::uuid AND channel=$2
		ON CONFLICT(channel_account_id,handling_policy_id) DO UPDATE SET is_default=true`, orgID, channel, policyID); err != nil {
		t.Fatalf("assign test Handling policy: %v", err)
	}
	if err := assignmentTx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	return policyID
}

func newAssistantTestConversationID(t *testing.T, f *dbtest.Fixture, ctx context.Context, orgID, channel string) string {
	t.Helper()
	accountID, conversationID := ids.New(), ids.New()
	provider, address := "imap_smtp", "assistant-"+ids.New()+"@example.com"
	if channel == "whatsapp" {
		provider, address = "whatsapp_cloud", "+1555"+ids.New()[:8]
	}
	if channel == "email" {
		f.Exec(t, ctx, `INSERT INTO channel_accounts(id,org_id,channel,provider,status,from_address,settings,inbox_status,outbox_status)
			VALUES($1::uuid,$2::uuid,$3,$4,'active',$5,'{"test":true}'::jsonb,'connected','connected')`, accountID, orgID, channel, provider, address)
	} else {
		f.Exec(t, ctx, `INSERT INTO channel_accounts(id,org_id,channel,provider,status,from_address,settings)
			VALUES($1::uuid,$2::uuid,$3,$4,'active',$5,'{"test":true}'::jsonb)`, accountID, orgID, channel, provider, address)
	}
	f.Exec(t, ctx, `INSERT INTO conversations(id,org_id,account_id,channel) VALUES($1::uuid,$2::uuid,$3::uuid,$4)`, conversationID, orgID, accountID, channel)
	return conversationID
}

func newAssistantTestInbound(t *testing.T, f *dbtest.Fixture, ctx context.Context, orgID, conversationID, channel string) string {
	t.Helper()
	messageID := ids.New()
	contact := "customer@example.com"
	if channel == "whatsapp" {
		contact = "+15551234567"
	}
	f.Exec(t, ctx, `INSERT INTO messages(id,org_id,conversation_id,account_id,direction,channel,from_addr,body_text,sent_at)
		SELECT $1::uuid,$2::uuid,c.id,c.account_id,'inbound',$3,$4,'Question',now()
		FROM conversations c WHERE c.id=$5::uuid`, messageID, orgID, channel, contact, conversationID)
	return messageID
}

// assistantTestOutcome is a minimal outcome for tests of persistence rules that
// do not depend on what the reply says.
func assistantTestOutcome() Outcome {
	return Outcome{
		Proposal:    Suggestion{ReplyIntent: "review", Confidence: 0.9, Unanswered: []string{}, Segments: []Segment{{Kind: SegmentCourtesy, Text: "Answer"}}},
		Disposition: Disposition{Intent: "review", Body: "Answer", State: "not_applicable"},
	}
}

func assistantCandidatesForOrg(items []runtime.Candidate, orgID string) []runtime.Candidate {
	filtered := make([]runtime.Candidate, 0, len(items))
	for _, item := range items {
		if item.OrgID == orgID {
			filtered = append(filtered, item)
		}
	}
	return filtered
}
