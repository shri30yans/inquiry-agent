//go:build integration

package channelsync

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/zyphrlabs/inquiry-agent/internal/agents"
	"github.com/zyphrlabs/inquiry-agent/internal/delivery"
	"github.com/zyphrlabs/inquiry-agent/internal/handling"
	"github.com/zyphrlabs/inquiry-agent/internal/integrations/email"
	"github.com/zyphrlabs/inquiry-agent/internal/outbound"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/clock"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/dbtest"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/secrets"
)

func outboundEventsForTest(t testing.TB, database *db.DB) handling.OutboundEvents {
	t.Helper()
	events, err := outbound.NewRepository(database.Querier(), database, nil)
	if err != nil {
		t.Fatal(err)
	}
	return events
}

func TestIntegrationAutomaticHandoffIsReservedOnceAndEscalated(t *testing.T) {
	var requests int
	var requestBody map[string]any
	var requestMu sync.Mutex
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestMu.Lock()
		defer requestMu.Unlock()
		requests++
		if r.Method != http.MethodPost || !strings.HasSuffix(r.URL.Path, "/messages") {
			t.Errorf("provider request = %s %s, want POST .../messages", r.Method, r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&requestBody); err != nil {
			t.Errorf("decode provider request: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"messages":[{"id":"wamid.auto-reply"}]}`))
	}))
	defer provider.Close()

	fx := newWhatsAppFixture(t)
	ctx := context.Background()
	box, err := secrets.NewRegistry(make([]byte, 32))
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	accessToken, err := box.Seal("integration-access-token")
	if err != nil {
		t.Fatalf("Seal: %v", err)
	}
	fx.f.Exec(t, ctx, `INSERT INTO channel_credentials(account_id,credential_key,secret_ciphertext) VALUES($1::uuid,'whatsapp_access_token',$2)`, fx.accountID, accessToken)
	settings, err := json.Marshal(map[string]string{"phone_number_id": fx.phoneID, "base_url": provider.URL})
	if err != nil {
		t.Fatalf("marshal account settings: %v", err)
	}
	fx.f.Exec(t, ctx, `UPDATE channel_accounts SET settings=$2::jsonb WHERE id=$1::uuid`, fx.accountID, string(settings))
	fallback := "I’ll check with our team and get back to you."
	policyID, agentID := setInboxTestPolicy(t, fx, fx.accountID, "whatsapp", "safe_auto", fallback)
	snapshot := inboxAgentPolicySnapshot(t, fx.f, fx.orgID, policyID, agentID, "safe_auto", fallback)

	conversationID, sourceID, draftID, requestID := ids.New(), ids.New(), ids.New(), ids.New()
	fx.f.Exec(t, ctx, `INSERT INTO conversations(id,org_id,account_id,channel,provider_thread_id,status,message_count,unread_count,last_message_at) VALUES($1::uuid,$2::uuid,$3::uuid,'whatsapp',$4,'open',1,1,now())`, conversationID, fx.orgID, fx.accountID, "thread-"+conversationID)
	fx.f.Exec(t, ctx, `INSERT INTO messages(id,org_id,conversation_id,account_id,direction,channel,provider_message_id,from_addr,from_name,body_text,sent_at) VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,'inbound','whatsapp','wamid.inbound-auto','+15550002222','Customer','Can you confirm a custom policy?',now())`, sourceID, fx.orgID, conversationID, fx.accountID)
	body := "I cannot confirm that from the published information."
	digest := sha256.Sum256([]byte(body))
	fx.f.Exec(t, ctx, `INSERT INTO drafts(id,org_id,conversation_id,channel,status,body_text,source,content_hash,source_message_id,reply_intent,auto_reply_state,auto_request_id,policy_snapshot)
		VALUES($1::uuid,$2::uuid,$3::uuid,'whatsapp','proposed',$4,'agent',$5,$6::uuid,'team_followup','queued',$7::uuid,
		       $8::jsonb)`, draftID, fx.orgID, conversationID, body, hex.EncodeToString(digest[:]), sourceID, requestID, snapshot)

	sender, err := delivery.NewAutomaticReplySender(fx.f.DB.Querier(), fx.f.DB, handling.NewPostgresAutomaticReplyPolicy(), outboundEventsForTest(t, fx.f.DB), box, email.Deps{Clock: clock.Real{}}, nil)
	if err != nil {
		t.Fatalf("NewAutomaticReplySender: %v", err)
	}
	var wg sync.WaitGroup
	results := make(chan int, 2)
	errorsSeen := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			count, err := sender.SendPending(ctx, 5)
			results <- count
			errorsSeen <- err
		}()
	}
	wg.Wait()
	close(results)
	close(errorsSeen)
	totalAttempts := 0
	for count := range results {
		totalAttempts += count
	}
	for err := range errorsSeen {
		if err != nil {
			t.Fatalf("SendPending: %v", err)
		}
	}
	if totalAttempts != 1 {
		t.Fatalf("automatic send attempts = %d, want 1", totalAttempts)
	}
	requestMu.Lock()
	if requests != 1 {
		t.Fatalf("provider calls = %d, want 1", requests)
	}
	if text, _ := requestBody["text"].(map[string]any); text["body"] != fallback {
		t.Fatalf("sent fallback = %#v, want configured handoff", requestBody["text"])
	}
	requestMu.Unlock()

	var conversationStatus, autoState, draftStatus, draftBody, outboundState, outboundProviderID string
	var humanTakeover bool
	if err := fx.f.Pool.QueryRow(ctx, `SELECT status,human_takeover FROM conversations WHERE id=$1::uuid`, conversationID).Scan(&conversationStatus, &humanTakeover); err != nil {
		t.Fatalf("load escalated conversation: %v", err)
	}
	if err := fx.f.Pool.QueryRow(ctx, `SELECT auto_reply_state,status,body_text FROM drafts WHERE id=$1::uuid`, draftID).Scan(&autoState, &draftStatus, &draftBody); err != nil {
		t.Fatalf("load sent draft: %v", err)
	}
	if err := fx.f.Pool.QueryRow(ctx, `SELECT delivery_status,provider_message_id FROM messages WHERE org_id=$1::uuid AND client_request_id=$2::uuid`, fx.orgID, requestID).Scan(&outboundState, &outboundProviderID); err != nil {
		t.Fatalf("load outbound message: %v", err)
	}
	if conversationStatus != "needs_attention" || !humanTakeover || autoState != "sent" || draftStatus != "sent" || draftBody != fallback || outboundState != "accepted_by_provider" || outboundProviderID != "wamid.auto-reply" {
		t.Fatalf("handoff result conversation=(%s,%v), draft=(%s,%s,%q), delivery=(%s,%s)", conversationStatus, humanTakeover, autoState, draftStatus, draftBody, outboundState, outboundProviderID)
	}
	if n := fx.count(t, `SELECT count(*) FROM conversation_escalations WHERE org_id=$1::uuid AND conversation_id=$2::uuid AND source_message_id=$3::uuid`, fx.orgID, conversationID, sourceID); n != 1 {
		t.Fatalf("team escalation records = %d, want 1", n)
	}
	if n := fx.count(t, `SELECT count(*) FROM messages WHERE conversation_id=$1::uuid AND direction='outbound' AND provider_message_id='wamid.auto-reply'`, conversationID); n != 1 {
		t.Fatalf("recorded auto replies = %d, want 1", n)
	}
}

func TestIntegrationExpiredWhatsAppHandoffEscalatesWithoutSending(t *testing.T) {
	var requests int
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests++
		w.WriteHeader(http.StatusOK)
	}))
	defer provider.Close()

	fx := newWhatsAppFixture(t)
	ctx := context.Background()
	box, err := secrets.NewRegistry(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	settings, err := json.Marshal(map[string]string{"phone_number_id": fx.phoneID, "base_url": provider.URL})
	if err != nil {
		t.Fatal(err)
	}
	fx.f.Exec(t, ctx, `UPDATE channel_accounts SET settings=$2::jsonb WHERE id=$1::uuid`, fx.accountID, string(settings))
	fallback := "I’ll check with our team and get back to you."
	policyID, agentID := setInboxTestPolicy(t, fx, fx.accountID, "whatsapp", "safe_auto", fallback)
	snapshot := inboxAgentPolicySnapshot(t, fx.f, fx.orgID, policyID, agentID, "safe_auto", fallback)

	insertQueuedHandoff := func(conversationID, sourceID, draftID, requestID string, ageHours int) {
		fx.f.Exec(t, ctx, `INSERT INTO conversations(id,org_id,account_id,channel,status,message_count,unread_count,last_message_at) VALUES($1::uuid,$2::uuid,$3::uuid,'whatsapp','open',1,1,now())`, conversationID, fx.orgID, fx.accountID)
		fx.f.Exec(t, ctx, `INSERT INTO messages(id,org_id,conversation_id,account_id,direction,channel,provider_message_id,from_addr,body_text,sent_at) VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,'inbound','whatsapp',$5,'+15550002222','Need staff help',now()-($6*interval '1 hour'))`, sourceID, fx.orgID, conversationID, fx.accountID, "wamid."+sourceID, ageHours)
		fx.f.Exec(t, ctx, `INSERT INTO drafts(id,org_id,conversation_id,channel,status,body_text,source,content_hash,source_message_id,reply_intent,auto_reply_state,auto_request_id,policy_snapshot)
			VALUES($1::uuid,$2::uuid,$3::uuid,'whatsapp','proposed',$4,'agent',repeat('0',64),$5::uuid,'team_followup','queued',$6::uuid,
			       $7::jsonb)`, draftID, fx.orgID, conversationID, fallback, sourceID, requestID, snapshot)
	}

	conversationID, sourceID, draftID := ids.New(), ids.New(), ids.New()
	requestID := ids.New()
	insertQueuedHandoff(conversationID, sourceID, draftID, requestID, 25)
	sender, err := delivery.NewAutomaticReplySender(fx.f.DB.Querier(), fx.f.DB, handling.NewPostgresAutomaticReplyPolicy(), outboundEventsForTest(t, fx.f.DB), box, email.Deps{Clock: clock.Real{}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if attempted, err := sender.SendPending(ctx, 5); err != nil || attempted != 0 {
		t.Fatalf("expired-window send = (%d,%v), want no provider attempt", attempted, err)
	}
	var conversationStatus, autoState string
	var humanTakeover bool
	if err := fx.f.Pool.QueryRow(ctx, `SELECT status,human_takeover FROM conversations WHERE id=$1::uuid`, conversationID).Scan(&conversationStatus, &humanTakeover); err != nil {
		t.Fatal(err)
	}
	if err := fx.f.Pool.QueryRow(ctx, `SELECT auto_reply_state FROM drafts WHERE id=$1::uuid`, draftID).Scan(&autoState); err != nil {
		t.Fatal(err)
	}
	if conversationStatus != "needs_attention" || !humanTakeover || autoState != "skipped" {
		t.Fatalf("expired handoff = conversation(%s,%v) draft(%s), want escalated/skipped", conversationStatus, humanTakeover, autoState)
	}
	if n := fx.count(t, `SELECT count(*) FROM conversation_escalations WHERE source_message_id=$1::uuid`, sourceID); n != 1 {
		t.Fatalf("expired handoff escalation count = %d, want 1", n)
	}

	// Turning the mode off after a reply is queued prevents delivery and does not
	// create an escalation that the workspace has just disabled.
	modeConversation, modeSource, modeDraft := ids.New(), ids.New(), ids.New()
	insertQueuedHandoff(modeConversation, modeSource, modeDraft, ids.New(), 0)
	setInboxTestPolicy(t, fx, fx.accountID, "whatsapp", "human", fallback)
	if attempted, err := sender.SendPending(ctx, 5); err != nil || attempted != 0 {
		t.Fatalf("disabled-mode send = (%d,%v), want no provider attempt", attempted, err)
	}
	if err := fx.f.Pool.QueryRow(ctx, `SELECT auto_reply_state FROM drafts WHERE id=$1::uuid`, modeDraft).Scan(&autoState); err != nil {
		t.Fatal(err)
	}
	if autoState != "skipped" || requests != 0 {
		t.Fatalf("disabled-mode draft state = %q, provider calls = %d; want skipped and none", autoState, requests)
	}
}

func TestIntegrationManualReplyCancelsAndSuppressesQueuedAutomaticReply(t *testing.T) {
	fx := newWhatsAppFixture(t)
	ctx := fx.ctx
	conversationID, sourceID, draftID := ids.New(), ids.New(), ids.New()
	fx.f.Exec(t, ctx, `INSERT INTO conversations(id,org_id,account_id,channel,status,message_count,unread_count,last_message_at)
		VALUES($1::uuid,$2::uuid,$3::uuid,'whatsapp','open',1,1,now())`, conversationID, fx.orgID, fx.accountID)
	fx.f.Exec(t, ctx, `INSERT INTO messages(id,org_id,conversation_id,account_id,direction,channel,provider_message_id,from_addr,body_text,sent_at)
		VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,'inbound','whatsapp','wamid.manual-auto-race','+15550002222','Question',now())`, sourceID, fx.orgID, conversationID, fx.accountID)
	fx.f.Exec(t, ctx, `INSERT INTO drafts(id,org_id,conversation_id,channel,status,body_text,source,content_hash,source_message_id,reply_intent,auto_reply_state,auto_request_id)
		VALUES($1::uuid,$2::uuid,$3::uuid,'whatsapp','proposed','Automatic answer','agent',repeat('0',64),$4::uuid,'answer','queued',$5::uuid)`, draftID, fx.orgID, conversationID, sourceID, ids.New())

	coordinator, err := delivery.NewReplyCoordinator(fx.f.DB.Querier(), fx.f.DB)
	if err != nil {
		t.Fatalf("delivery.NewReplyCoordinator: %v", err)
	}
	messageID, created, err := coordinator.Reserve(ctx, delivery.ReplyReservation{
		OrganizationID: fx.orgID, ConversationID: conversationID, AccountID: fx.accountID,
		Channel: "whatsapp", Body: "A person is replying now.", ClientRequestID: ids.New(), SourceMessageID: sourceID,
		Envelope: delivery.ReplyEnvelope{FromAddress: "+15550001111", To: []delivery.ReplyMailbox{{Address: "+15550002222"}}},
	})
	if err != nil || !created || messageID == "" {
		t.Fatalf("Reserve manual reply = (%q,%v,%v), want created", messageID, created, err)
	}
	var draftStatus, autoState string
	if err := fx.f.Pool.QueryRow(ctx, `SELECT status,auto_reply_state FROM drafts WHERE id=$1::uuid`, draftID).Scan(&draftStatus, &autoState); err != nil {
		t.Fatalf("load superseded draft: %v", err)
	}
	if draftStatus != "cancelled" || autoState != "skipped" {
		t.Fatalf("queued draft after manual reply = (%s,%s), want cancelled/skipped", draftStatus, autoState)
	}

	// Exercise the worker-side guard too: even if a queued state reappears after
	// the manual reservation, the existing outbound source prevents a second send.
	fx.f.Exec(t, ctx, `UPDATE drafts SET status='proposed',auto_reply_state='queued',rejection_reason=NULL WHERE id=$1::uuid`, draftID)
	box, err := secrets.NewRegistry(make([]byte, 32))
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	sender, err := delivery.NewAutomaticReplySender(fx.f.DB.Querier(), fx.f.DB, handling.NewPostgresAutomaticReplyPolicy(), outboundEventsForTest(t, fx.f.DB), box, email.Deps{Clock: clock.Real{}}, nil)
	if err != nil {
		t.Fatalf("NewAutomaticReplySender: %v", err)
	}
	if attempted, err := sender.SendPending(ctx, 5); err != nil || attempted != 0 {
		t.Fatalf("automatic attempts after manual reservation = (%d,%v), want zero", attempted, err)
	}
	if err := fx.f.Pool.QueryRow(ctx, `SELECT status,auto_reply_state FROM drafts WHERE id=$1::uuid`, draftID).Scan(&draftStatus, &autoState); err != nil {
		t.Fatalf("reload superseded draft: %v", err)
	}
	if draftStatus != "cancelled" || autoState != "skipped" {
		t.Fatalf("draft after automatic guard = (%s,%s), want cancelled/skipped", draftStatus, autoState)
	}
}

func setInboxTestPolicy(t *testing.T, fx *whatsappFixture, accountID, channel, mode, handoff string) (string, string) {
	return setInboxPolicyForAccount(t, fx.f, fx.orgID, accountID, channel, mode, handoff)
}

func setInboxPolicyForAccount(t *testing.T, f *dbtest.Fixture, orgID, accountID, channel, mode, handoff string) (string, string) {
	t.Helper()
	responseMode := mode
	if responseMode == "off" {
		responseMode = "human"
	}
	ctx := context.Background()
	repository, err := agents.NewPostgresRepository(f.DB.Querier(), f.DB)
	if err != nil {
		t.Fatal(err)
	}
	manager, err := agents.NewAgentManager(repository)
	if err != nil {
		t.Fatal(err)
	}
	var agentID string
	var revision int64
	lookupErr := f.Pool.QueryRow(ctx, `SELECT id::text,revision FROM agents WHERE org_id=$1::uuid AND name='Inbox test Agent'`, orgID).Scan(&agentID, &revision)
	var agent agents.AgentState
	if errors.Is(lookupErr, pgx.ErrNoRows) {
		agent, err = manager.Create(ctx, orgID, "", "Inbox test Agent", "Answer support questions accurately.", "")
	} else if lookupErr != nil {
		t.Fatalf("find inbox test Agent: %v", lookupErr)
	} else {
		agent, err = manager.Update(ctx, orgID, agentID, "", revision, "Inbox test Agent", "Answer support questions accurately.", "")
	}
	if err != nil {
		t.Fatalf("save inbox test Agent: %v", err)
	}
	if _, err := manager.Publish(ctx, orgID, agent.ID, "", agent.Revision); err != nil {
		t.Fatalf("publish inbox test Agent: %v", err)
	}
	agentID = agent.ID
	var policyID string
	if err := f.Pool.QueryRow(ctx, `INSERT INTO handling_policies(org_id,name,response_mode,handoff_message,agent_id)
		VALUES($1::uuid,initcap($2::text) || ' inbox test handling',$3,$4,$5::uuid)
		ON CONFLICT(org_id,name) DO UPDATE SET response_mode=EXCLUDED.response_mode,handoff_message=EXCLUDED.handoff_message,agent_id=EXCLUDED.agent_id
		RETURNING id::text`, orgID, channel, responseMode, handoff, agentID).Scan(&policyID); err != nil {
		t.Fatalf("upsert inbox test Handling policy: %v", err)
	}
	assignmentTx, err := f.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer assignmentTx.Rollback(ctx)
	if _, err := assignmentTx.Exec(ctx, `UPDATE channel_policy_assignments SET is_default=false
		WHERE org_id=$1::uuid AND channel_account_id=$2::uuid AND is_default`, orgID, accountID); err != nil {
		t.Fatalf("clear inbox test default policy: %v", err)
	}
	if _, err := assignmentTx.Exec(ctx, `INSERT INTO channel_policy_assignments(org_id,channel_account_id,handling_policy_id,is_default)
		VALUES($1::uuid,$2::uuid,$3::uuid,true)
		ON CONFLICT(channel_account_id,handling_policy_id) DO UPDATE SET is_default=true`, orgID, accountID, policyID); err != nil {
		t.Fatalf("assign inbox test Handling policy for %s: %v", channel, err)
	}
	if err := assignmentTx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	return policyID, agentID
}

func inboxAgentPolicySnapshot(t *testing.T, f *dbtest.Fixture, orgID, policyID, agentID, mode, handoff string) []byte {
	t.Helper()
	var snapshot []byte
	err := f.Pool.QueryRow(context.Background(), `SELECT jsonb_build_object(
		'policy_id',$1::text,'agent_id',$2::text,'agent_version',v.version,'response_mode',$3::text,
		'instructions',v.instructions,'safety_rules',v.safety_rules,'handoff_message',$4::text)
		FROM agent_activations active JOIN agent_versions v ON v.org_id=active.org_id AND v.agent_id=active.agent_id AND v.version=active.version
		WHERE active.org_id=$5::uuid AND active.agent_id=$2::uuid ORDER BY active.activated_at DESC,active.id DESC LIMIT 1`,
		policyID, agentID, mode, handoff, orgID).Scan(&snapshot)
	if err != nil {
		t.Fatalf("build inbox test policy snapshot: %v", err)
	}
	return snapshot
}
