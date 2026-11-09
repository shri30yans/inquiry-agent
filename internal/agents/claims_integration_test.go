//go:build integration

package agents

import (
	"context"
	"fmt"
	"github.com/zyphrlabs/inquiry-agent/internal/runtime"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/dbtest"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

func TestIntegrationGenerationClaimFencesConcurrentAndExpiredWorkers(t *testing.T) {
	f := dbtest.New(t)
	ctx := context.Background()
	org := newAssistantTestOrganization(t, f, ctx)
	conversation := newAssistantTestConversationID(t, f, ctx, org, "email")
	message := newAssistantTestInbound(t, f, ctx, org, conversation, "email")
	setAssistantTestPolicy(t, f, ctx, org, "email", "draft_only", "", defaultAssistantTestHandoff)
	repo, _ := NewPostgresRepository(f.DB.Querier(), f.DB)
	items, err := repo.Pending(ctx, 10000, MaxDraftAttempts)
	if err != nil {
		t.Fatal(err)
	}
	var item runtime.Candidate
	for _, c := range items {
		if c.MessageID == message {
			item = c
		}
	}
	if item.MessageID == "" {
		t.Fatal("candidate missing")
	}
	results := make(chan runtime.Candidate, 2)
	errs := make(chan error, 2)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c, ok, err := repo.Claim(ctx, item, MaxDraftAttempts)
			errs <- err
			if ok {
				results <- c
			}
		}()
	}
	wg.Wait()
	close(results)
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(results) != 1 {
		t.Fatalf("concurrent workers obtained %d claims", len(results))
	}
	old := <-results
	f.Exec(t, ctx, "UPDATE assistant_draft_attempts SET lease_expires_at=now()-interval '1 second' WHERE source_message_id=$1::uuid", message)
	current, ok, err := repo.Claim(ctx, item, MaxDraftAttempts)
	if err != nil || !ok {
		t.Fatalf("reclaim: %v %v", ok, err)
	}
	if saved, err := repo.SaveDraft(ctx, old, assistantTestOutcome()); err != nil || saved {
		t.Fatalf("expired worker saved draft: %v %v", saved, err)
	}
	if saved, err := repo.SaveDraft(ctx, current, assistantTestOutcome()); err != nil || !saved {
		t.Fatalf("current worker failed to save: %v %v", saved, err)
	}
}

func TestIntegrationHistoryReturnsLongConversationAndOmitsFailedOrUnknownSends(t *testing.T) {
	f := dbtest.New(t)
	ctx := context.Background()
	org := newAssistantTestOrganization(t, f, ctx)
	conversation := newAssistantTestConversationID(t, f, ctx, org, "email")
	message := newAssistantTestInbound(t, f, ctx, org, conversation, "email")
	body := strings.Repeat("A line with a newline\n", 500) + "🙂 invoice"
	f.Exec(t, ctx, "UPDATE messages SET body_text=$2 WHERE id=$1::uuid", message, body)
	for i := 0; i < 40; i++ {
		minute := i
		inboundBody := fmt.Sprintf("Earlier customer question %02d", i)
		outboundBody := fmt.Sprintf("Earlier staff response %02d", i)
		if i == 0 {
			inboundBody = "Earlier invoice question about the balance due"
			outboundBody = "Staff discussed the invoice balance and next steps"
		}
		f.Exec(t, ctx, `INSERT INTO messages(org_id,conversation_id,account_id,direction,channel,body_text,sent_at,received_at,created_at)
			SELECT org_id,conversation_id,account_id,'inbound',channel,$2,
			       now()-interval '1 day'+($3*2)*interval '1 minute',
			       now()-interval '1 day'+($3*2)*interval '1 minute',
			       now()-interval '1 day'+($3*2)*interval '1 minute'
			FROM messages WHERE id=$1::uuid`, message, inboundBody, minute)
		f.Exec(t, ctx, `INSERT INTO messages(org_id,conversation_id,account_id,direction,channel,body_text,delivery_status,sent_at,received_at,created_at)
			SELECT org_id,conversation_id,account_id,'outbound',channel,$2,'delivered',
			       now()-interval '1 day'+($3*2+1)*interval '1 minute',
			       now()-interval '1 day'+($3*2+1)*interval '1 minute',now()-interval '1 day'+($3*2+1)*interval '1 minute'
			FROM messages WHERE id=$1::uuid`, message, outboundBody, minute)
	}
	f.Exec(t, ctx, "INSERT INTO messages(org_id,conversation_id,account_id,direction,channel,body_text,delivery_status,sent_at) SELECT org_id,conversation_id,account_id,'outbound',channel,'Never reached customer','failed',now() FROM messages WHERE id=$1::uuid", message)
	f.Exec(t, ctx, "INSERT INTO messages(org_id,conversation_id,account_id,direction,channel,body_text,delivery_status,sent_at) SELECT org_id,conversation_id,account_id,'outbound',channel,'Delivery is unknown','unknown',now() FROM messages WHERE id=$1::uuid", message)
	repo, _ := NewPostgresRepository(f.DB.Querier(), f.DB)
	snapshot, err := repo.History(ctx, runtime.Candidate{OrgID: org, MessageID: message, ConversationID: conversation, MessageText: body})
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.TotalMessages != 81 || len(snapshot.Messages) > historyRecentCandidateLimit+historyRelevantCandidateLimit+1 || snapshot.Messages[len(snapshot.Messages)-1].ID != message || snapshot.Messages[len(snapshot.Messages)-1].Content != body {
		t.Fatalf("history did not bound retrieval and retain the full current turn: total=%d retrieved=%d", snapshot.TotalMessages, len(snapshot.Messages))
	}
	if len(snapshot.Messages) >= snapshot.TotalMessages {
		t.Fatalf("history retrieval was not bounded for a long conversation: total=%d retrieved=%d", snapshot.TotalMessages, len(snapshot.Messages))
	}
	foundOlderInvoiceQuestion, foundOlderInvoiceResponse := false, false
	for _, item := range snapshot.Messages {
		foundOlderInvoiceQuestion = foundOlderInvoiceQuestion || strings.Contains(item.Content, "Earlier invoice question")
		foundOlderInvoiceResponse = foundOlderInvoiceResponse || strings.Contains(item.Content, "Staff discussed the invoice")
	}
	if !foundOlderInvoiceQuestion || !foundOlderInvoiceResponse {
		t.Fatalf("full-text retrieval missed older matching inquiry context: question=%v response=%v", foundOlderInvoiceQuestion, foundOlderInvoiceResponse)
	}
	if !utf8.ValidString(snapshot.Messages[len(snapshot.Messages)-1].Content) {
		t.Fatal("history returned invalid UTF-8")
	}
	for _, item := range snapshot.Messages {
		if item.Content == "Never reached customer" || item.Content == "Delivery is unknown" {
			t.Fatalf("history included non-delivered outbound text: %q", item.Content)
		}
	}
	current := snapshot.Messages[len(snapshot.Messages)-1]
	base := GenerationInput{Channel: "email"}
	base.History = []Message{current}
	base.HistoryContext = HistoryContext{
		TotalMessages: snapshot.TotalMessages, RetrievedMessages: len(snapshot.Messages), IncludedMessages: 1,
		OmittedMessages: snapshot.TotalMessages - 1, RetrievalTruncated: len(snapshot.Messages) < snapshot.TotalMessages,
		Truncated: snapshot.TotalMessages > 1, Selection: historySelectionPolicy,
	}
	minimum, err := modelInputTokenUpperBound(base)
	if err != nil {
		t.Fatal(err)
	}
	selected, err := selectHistory(snapshot, message, GenerationInput{Channel: "email"}, minimum+100)
	if err != nil {
		t.Fatal(err)
	}
	if selected.History[len(selected.History)-1] != current || !selected.HistoryContext.Truncated || !selected.HistoryContext.RetrievalTruncated {
		t.Fatalf("budgeted history did not keep the full current turn and report omissions: %+v", selected.HistoryContext)
	}
	if estimated, err := modelInputTokenUpperBound(selected); err != nil || estimated > minimum+100 {
		t.Fatalf("selected history estimate=%d err=%v budget=%d", estimated, err, minimum+100)
	}
}

func TestIntegrationGenerationWaitsForEveryApplicableWorkflow(t *testing.T) {
	f := dbtest.New(t)
	ctx := context.Background()
	org := newAssistantTestOrganization(t, f, ctx)
	conversation := newAssistantTestConversationID(t, f, ctx, org, "email")
	message := newAssistantTestInbound(t, f, ctx, org, conversation, "email")
	setAssistantTestPolicy(t, f, ctx, org, "email", "safe_auto", "", defaultAssistantTestHandoff)
	user, workflow, version := ids.New(), ids.New(), ids.New()
	f.Exec(t, ctx, "INSERT INTO users(id,email,auth_subject) VALUES($1::uuid,$2,$3)", user, ids.New()+"@example.test", ids.New())
	f.Exec(t, ctx, "INSERT INTO workflows(id,org_id,name) VALUES($1::uuid,$2::uuid,'Pending review policy')", workflow, org)
	f.Exec(t, ctx, "INSERT INTO workflow_versions(id,org_id,workflow_id,version,definition,checksum,status,published_by,published_at) VALUES($1::uuid,$2::uuid,$3::uuid,1,'{}',repeat('a',64),'published',$4::uuid,now()-interval '1 hour')", version, org, workflow, user)
	f.Exec(t, ctx, "UPDATE workflows SET status='active',current_version_id=$2::uuid,active_since=now()-interval '1 hour' WHERE id=$1::uuid", workflow, version)
	repo, _ := NewPostgresRepository(f.DB.Querier(), f.DB)
	item := runtime.Candidate{MessageID: message, OrgID: org, ConversationID: conversation, Channel: "email"}
	if _, ok, err := repo.Claim(ctx, item, MaxDraftAttempts); err != nil || ok {
		t.Fatalf("generated before workflow completed: %v %v", ok, err)
	}
	run := ids.New()
	f.Exec(t, ctx, "INSERT INTO workflow_runs(id,org_id,workflow_id,workflow_version_id,source_message_id,conversation_id,mode,status,definition_snapshot,input_snapshot) VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,$5::uuid,$6::uuid,'live','failed','{}','{}')", run, org, workflow, version, message, conversation)
	if _, ok, err := repo.Claim(ctx, item, MaxDraftAttempts); err != nil || ok {
		t.Fatalf("generated after failed workflow: %v %v", ok, err)
	}
	f.Exec(t, ctx, "UPDATE workflow_runs SET status='completed' WHERE id=$1::uuid", run)
	if _, ok, err := repo.Claim(ctx, item, MaxDraftAttempts); err != nil || !ok {
		t.Fatalf("completed workflow did not unblock generation: %v %v", ok, err)
	}
}

func TestIntegrationFreshnessUsesLocalReceiptAndSuppressesCoveredSources(t *testing.T) {
	f := dbtest.New(t)
	ctx := context.Background()
	org := newAssistantTestOrganization(t, f, ctx)
	conversation := newAssistantTestConversationID(t, f, ctx, org, "email")
	old := newAssistantTestInbound(t, f, ctx, org, conversation, "email")
	setAssistantTestPolicy(t, f, ctx, org, "email", "draft_only", "", defaultAssistantTestHandoff)
	// A customer-controlled Date header must not make an old email permanently
	// outrank a newly received inquiry.
	f.Exec(t, ctx, "UPDATE messages SET sent_at=now()+interval '100 years',received_at=now()-interval '1 minute' WHERE id=$1::uuid", old)
	latest := ids.New()
	f.Exec(t, ctx, `INSERT INTO messages(id,org_id,conversation_id,account_id,direction,channel,body_text,sent_at,received_at)
		SELECT $2::uuid,org_id,conversation_id,account_id,'inbound',channel,'New question',now()-interval '1 day',now()
		FROM messages WHERE id=$1::uuid`, old, latest)
	repo, _ := NewPostgresRepository(f.DB.Querier(), f.DB)
	items, err := repo.Pending(ctx, 10000, MaxDraftAttempts)
	if err != nil {
		t.Fatal(err)
	}
	var candidate runtime.Candidate
	for _, item := range items {
		if item.ConversationID != conversation {
			continue
		}
		if item.MessageID != latest {
			t.Fatalf("selected stale provider timestamp: %s", item.MessageID)
		}
		candidate = item
	}
	if candidate.MessageID == "" {
		t.Fatal("latest local receipt missing")
	}
	claimed, ok, err := repo.Claim(ctx, candidate, MaxDraftAttempts)
	if err != nil || !ok {
		t.Fatalf("claim latest receipt: %v %v", ok, err)
	}
	// A human can respond while generation runs; that paid result must not
	// create a new actionable or automatic draft for the covered inquiry.
	f.Exec(t, ctx, `INSERT INTO messages(org_id,conversation_id,account_id,direction,channel,body_text,sent_at,delivery_status,source_message_id)
		SELECT org_id,conversation_id,account_id,'outbound',channel,'Already answered',now(),'accepted_by_provider',id
		FROM messages WHERE id=$1::uuid`, latest)
	if saved, err := repo.SaveDraft(ctx, claimed, assistantTestOutcome()); err != nil || saved {
		t.Fatalf("saved a draft after human response: %v %v", saved, err)
	}
}

func TestIntegrationCustomerHistoryCrossesChannelsWithoutCrossingIdentityOrTenant(t *testing.T) {
	f := dbtest.New(t)
	ctx := context.Background()
	org := newAssistantTestOrganization(t, f, ctx)
	customer := ids.New()
	f.Exec(t, ctx, `INSERT INTO customers(id,org_id,display_name,source_channel) VALUES($1::uuid,$2::uuid,'Linked customer','manual')`, customer, org)
	emailThread := newAssistantTestConversationID(t, f, ctx, org, "email")
	waThread := newAssistantTestConversationID(t, f, ctx, org, "whatsapp")
	unlinkedThread := newAssistantTestConversationID(t, f, ctx, org, "email")
	f.Exec(t, ctx, `UPDATE conversations SET customer_id=$2::uuid WHERE id=ANY($1::uuid[])`, []string{emailThread, waThread}, customer)
	emailMessage := newAssistantTestInbound(t, f, ctx, org, emailThread, "email")
	f.Exec(t, ctx, `UPDATE messages SET body_text='My order is INV-123',sent_at=now()-interval '1 day' WHERE id=$1::uuid`, emailMessage)
	_ = newAssistantTestInbound(t, f, ctx, org, unlinkedThread, "email")
	waMessage := newAssistantTestInbound(t, f, ctx, org, waThread, "whatsapp")
	f.Exec(t, ctx, `UPDATE messages SET body_text='Continue my order question here' WHERE id=$1::uuid`, waMessage)
	repo, _ := NewPostgresRepository(f.DB.Querier(), f.DB)
	snapshot, err := repo.History(ctx, runtime.Candidate{OrgID: org, ConversationID: waThread, MessageID: waMessage, MessageText: "Continue my order question here"})
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.TotalMessages != 2 || snapshot.RelatedMessages != 1 || len(snapshot.Messages) != 2 {
		t.Fatalf("customer history=%+v", snapshot)
	}
	if snapshot.Messages[0].ID != emailMessage || snapshot.Messages[0].Channel != "email" || snapshot.Messages[0].ConversationID != emailThread || snapshot.Messages[1].ID != waMessage {
		t.Fatalf("history provenance=%+v", snapshot.Messages)
	}
	otherOrg := newAssistantTestOrganization(t, f, ctx)
	foreign, err := repo.History(ctx, runtime.Candidate{OrgID: otherOrg, ConversationID: waThread, MessageID: waMessage})
	if err != nil || len(foreign.Messages) != 0 {
		t.Fatalf("cross-tenant history=%+v err=%v", foreign, err)
	}
}
