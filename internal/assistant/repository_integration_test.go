//go:build integration

package assistant

import (
	"context"
	"testing"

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
	f.Exec(t, ctx, `INSERT INTO assistant_channel_policies(org_id,channel,instructions,reply_mode,handoff_message)
		VALUES($1::uuid,'email','Email guidance','draft_only','Email handoff'),($1::uuid,'whatsapp','WhatsApp guidance','safe_auto','WhatsApp handoff')`, orgID)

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
	byMessage := make(map[string]Candidate, len(candidates))
	for _, candidate := range candidates {
		byMessage[candidate.MessageID] = candidate
	}
	if got := byMessage[emailMessage]; got.Channel != "email" || got.ReplyMode != "draft_only" || got.Instructions != "Email guidance" || got.HandoffMessage != "Email handoff" {
		t.Errorf("email candidate = %+v, want email settings", got)
	}
	if got := byMessage[whatsAppMessage]; got.Channel != "whatsapp" || got.ReplyMode != "safe_auto" || got.Instructions != "WhatsApp guidance" || got.HandoffMessage != "WhatsApp handoff" {
		t.Errorf("WhatsApp candidate = %+v, want WhatsApp settings", got)
	}
	f.Exec(t, ctx, `UPDATE assistant_channel_policies SET reply_mode='off' WHERE org_id=$1::uuid AND channel='email'`, orgID)
	candidates, err = repository.Pending(ctx, 1000, MaxDraftAttempts)
	if err != nil {
		t.Fatal(err)
	}
	candidates = assistantCandidatesForOrg(candidates, orgID)
	if len(candidates) != 1 || candidates[0].MessageID != whatsAppMessage {
		t.Fatalf("pending after email mode off = %+v, want WhatsApp candidate only", candidates)
	}
	f.Exec(t, ctx, `UPDATE assistant_channel_policies SET reply_mode='off' WHERE org_id=$1::uuid`, orgID)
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
	f.Exec(t, ctx, `INSERT INTO assistant_channel_policies(org_id,channel,reply_mode) VALUES($1::uuid,'email','safe_auto'),($1::uuid,'whatsapp','off')`, orgID)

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
	f.Exec(t, ctx, `UPDATE assistant_channel_policies SET reply_mode='off' WHERE org_id=$1::uuid AND channel='email'`, orgID)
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
	f.Exec(t, ctx, `INSERT INTO assistant_channel_policies(org_id,channel,instructions,reply_mode,handoff_message)
		VALUES($1::uuid,'email','Email guidance','draft_only','Email handoff'),($1::uuid,'whatsapp','WhatsApp guidance','safe_auto','WhatsApp handoff')`, orgID)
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
	byMessage := make(map[string]Candidate, len(candidates))
	for _, candidate := range candidates {
		byMessage[candidate.MessageID] = candidate
	}

	// A newer customer message arriving during model generation invalidates the
	// candidate, even though its original source message still exists.
	f.Exec(t, ctx, `INSERT INTO messages(org_id,conversation_id,account_id,direction,channel,body_text,sent_at)
		SELECT $1::uuid,$2::uuid,account_id,'inbound','email','newer question',now()+interval '1 second'
		FROM conversations WHERE id=$2::uuid`, orgID, conversationIDs[0])
	if saved, err := repository.SaveDraft(ctx, byMessage[messageIDs[0]], assistantTestSuggestion(), nil); err != nil || saved {
		t.Fatalf("save after newer inbound = (%v,%v), want false without error", saved, err)
	}

	// Human takeover during generation invalidates the response too.
	f.Exec(t, ctx, `UPDATE conversations SET human_takeover=true WHERE id=$1::uuid`, conversationIDs[1])
	if saved, err := repository.SaveDraft(ctx, byMessage[messageIDs[1]], assistantTestSuggestion(), nil); err != nil || saved {
		t.Fatalf("save after human takeover = (%v,%v), want false without error", saved, err)
	}

	// A channel mode change invalidates the candidate. The settings snapshot
	// must still match the one used to construct the prompt.
	f.Exec(t, ctx, `UPDATE assistant_channel_policies SET reply_mode='off' WHERE org_id=$1::uuid AND channel='email'`, orgID)
	if saved, err := repository.SaveDraft(ctx, byMessage[messageIDs[2]], assistantTestSuggestion(), nil); err != nil || saved {
		t.Fatalf("save after assistant mode change = (%v,%v), want false without error", saved, err)
	}
	var count int
	if err := f.Pool.QueryRow(ctx, `SELECT count(*) FROM drafts WHERE org_id=$1::uuid`, orgID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("persisted drafts = %d, want none", count)
	}
	f.Exec(t, ctx, `UPDATE assistant_channel_policies SET reply_mode='off' WHERE org_id=$1::uuid`, orgID)
}

func TestIntegrationSaveDraftQueuesOnlySafeAutoEligibleActions(t *testing.T) {
	f := dbtest.New(t)
	ctx := context.Background()
	orgID := newAssistantTestOrganization(t, f, ctx)
	answerConversation := newAssistantTestConversationID(t, f, ctx, orgID, "email")
	handoffConversation := newAssistantTestConversationID(t, f, ctx, orgID, "whatsapp")
	f.Exec(t, ctx, `INSERT INTO assistant_channel_policies(org_id,channel,instructions,reply_mode,handoff_message)
		VALUES($1::uuid,'email','Email guidance','safe_auto','Email handoff'),($1::uuid,'whatsapp','WhatsApp guidance','safe_auto','Configured WhatsApp handoff')`, orgID)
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
	byMessage := make(map[string]Candidate, len(candidates))
	for _, candidate := range candidates {
		byMessage[candidate.MessageID] = candidate
	}
	if len(candidates) != 2 {
		t.Fatalf("pending candidates = %d, want two", len(candidates))
	}

	answer := Suggestion{Reply: "Our hours are 9 to 5.", ReplyIntent: "answer", Confidence: 0.01, KnowledgeUsed: []string{"published-fact"}}
	if saved, err := repository.SaveDraft(ctx, byMessage[answerMessage], answer, []KnowledgeFact{{ID: "published-fact", Version: 1, Body: answer.Reply}}); err != nil || !saved {
		t.Fatalf("save grounded answer = (%v,%v), want inserted draft", saved, err)
	}
	handoff := Suggestion{Reply: "Invented handoff promise", ReplyIntent: "team_followup", Confidence: 1}
	if saved, err := repository.SaveDraft(ctx, byMessage[handoffMessage], handoff, nil); err != nil || !saved {
		t.Fatalf("save handoff = (%v,%v), want inserted draft", saved, err)
	}
	var answerIntent, answerState, answerBody string
	var answerRequestID string
	if err := f.Pool.QueryRow(ctx, `SELECT reply_intent,auto_reply_state,body_text,COALESCE(auto_request_id::text,'') FROM drafts WHERE source_message_id=$1::uuid`, answerMessage).Scan(&answerIntent, &answerState, &answerBody, &answerRequestID); err != nil {
		t.Fatal(err)
	}
	if answerIntent != "answer" || answerState != "queued" || answerBody != answer.Reply || answerRequestID == "" {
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
	f.Exec(t, ctx, `UPDATE assistant_channel_policies SET reply_mode='off' WHERE org_id=$1::uuid`, orgID)
}

func newAssistantTestOrganization(t *testing.T, f *dbtest.Fixture, ctx context.Context) string {
	t.Helper()
	id := ids.New()
	f.Exec(t, ctx, `INSERT INTO organizations(id,name,slug,status) VALUES($1::uuid,'Assistant integration','assistant-' || replace($2::text,'-',''),'active')`, id, ids.New())
	t.Cleanup(func() {
		f.Exec(t, context.Background(), `UPDATE assistant_channel_policies SET reply_mode='off' WHERE org_id=$1::uuid`, id)
	})
	return id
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

func assistantTestSuggestion() Suggestion {
	return Suggestion{Reply: "Answer", Confidence: 0.9, Unanswered: []string{}}
}

func assistantCandidatesForOrg(items []Candidate, orgID string) []Candidate {
	filtered := make([]Candidate, 0, len(items))
	for _, item := range items {
		if item.OrgID == orgID {
			filtered = append(filtered, item)
		}
	}
	return filtered
}
