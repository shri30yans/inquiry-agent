//go:build integration

package scenarios

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/agents/agentstest"
	"github.com/zyphrlabs/inquiry-agent/internal/channels"
	"github.com/zyphrlabs/inquiry-agent/internal/channelsync"
	"github.com/zyphrlabs/inquiry-agent/internal/conversations"
	"github.com/zyphrlabs/inquiry-agent/internal/integrations/email"
	_ "github.com/zyphrlabs/inquiry-agent/internal/integrations/email/imapsmtp"
	"github.com/zyphrlabs/inquiry-agent/internal/integrations/email/mailsandbox"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/blobstore"
	"github.com/zyphrlabs/inquiry-agent/internal/runtime"
)

const sandboxPassword = "sandbox-app-password"

// emailScenario is a workspace whose default handling policy answers a
// connected sandbox mailbox, plus the worker steps that move mail through it.
type emailScenario struct {
	*scenarioFixture
	box     *mailsandbox.Sandbox
	account string
	syncer  *channelsync.EmailSyncer
	// sender is the customer's From header; tests that need several unrelated
	// customers change it between messages.
	sender string
}

func newEmailScenario(t *testing.T) *emailScenario {
	t.Helper()
	f := newScenario(t)
	ctx := context.Background()
	const address = "support@inquiry.test"
	box, err := mailsandbox.Start(address, sandboxPassword)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = box.Close() })
	settings, err := json.Marshal(map[string]any{
		"imap_host": "127.0.0.1", "imap_port": box.IMAPPort, "imap_user": address, "imap_tls": "none",
		"smtp_host": "127.0.0.1", "smtp_port": box.SMTPPort, "smtp_user": address, "smtp_tls": "none",
	})
	if err != nil {
		t.Fatal(err)
	}
	account, err := f.api.ChannelRepo.Create(ctx, f.org, channels.NewAccount{Channel: "email", Provider: "imap_smtp", Name: "Support mailbox", Address: address, Settings: settings, Capabilities: json.RawMessage(`{}`)})
	if err != nil {
		t.Fatalf("create email channel: %v", err)
	}
	secret, err := f.api.Box.Seal(sandboxPassword)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"imap_login", "smtp_login"} {
		f.db.Exec(t, ctx, `INSERT INTO channel_credentials(account_id,credential_key,secret_ciphertext) VALUES($1::uuid,$2,$3)`, account, key, secret)
	}
	f.db.Exec(t, ctx, `UPDATE channel_accounts SET status='active',inbox_status='connected',outbox_status='connected' WHERE id=$1::uuid`, account)
	var policy string
	if err := f.db.Pool.QueryRow(ctx, `SELECT handling_policy_id::text FROM channel_policy_assignments WHERE channel_account_id=$1::uuid AND is_default`, f.channel).Scan(&policy); err != nil {
		t.Fatalf("load scenario policy: %v", err)
	}
	if err := f.api.HandlingRepo.AssignDefault(ctx, f.org, account, policy, f.actor); err != nil {
		t.Fatalf("assign policy to mailbox: %v", err)
	}
	files, err := blobstore.NewLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	syncer, err := channelsync.NewEmailSyncer(f.db.DB, f.api.Box, email.Deps{}, files, conversations.NewIngest(files, email.DefaultLimits().MaxAttachmentBytes, nil))
	if err != nil {
		t.Fatal(err)
	}
	return &emailScenario{scenarioFixture: f, box: box, account: account, syncer: syncer, sender: "Ada Customer <ada@example.test>"}
}

// receive delivers a customer email. Mail stamped before the channel was
// connected is history, never live work, and IMAP arrival times have
// one-second resolution, so a second passes first.
func (e *emailScenario) receive(t *testing.T, id, subject, body string) {
	t.Helper()
	time.Sleep(1100 * time.Millisecond)
	if err := e.box.Deliver(mailsandbox.Message{ID: id, From: e.sender, Subject: subject, Body: body}); err != nil {
		t.Fatalf("deliver customer email: %v", err)
	}
}

// workerPass is one tick of the worker: sync the mailbox, let the Agent draft,
// send what the policy allows.
func (e *emailScenario) workerPass(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	if _, err := e.syncer.SyncAccount(ctx, e.org, e.account); err != nil {
		t.Fatalf("sync mailbox: %v", err)
	}
	if _, err := e.api.AgentTester.GeneratePending(ctx, 5); err != nil {
		t.Fatalf("generate reply: %v", err)
	}
	e.sendAutomaticReplies(t)
}

func (e *emailScenario) wantOneReply(t *testing.T, inReplyTo, subject, bodyPart string) {
	t.Helper()
	sent := e.box.Sent()
	if len(sent) != 1 {
		t.Fatalf("SMTP accepted %d replies, want exactly 1", len(sent))
	}
	reply := sent[0]
	if len(reply.To) != 1 || reply.To[0] != "ada@example.test" {
		t.Fatalf("reply recipients = %v", reply.To)
	}
	for _, want := range []string{"In-Reply-To: <" + inReplyTo + ">", "Subject: " + subject, bodyPart} {
		if !strings.Contains(reply.Raw, want) {
			t.Errorf("reply is missing %q:\n%s", want, reply.Raw)
		}
	}
}

func TestIntegrationInboundEmailGetsAFlexibleCitedAnswerOnce(t *testing.T) {
	e := newEmailScenario(t)
	const quote = "Quotes require product, quantity, and a contact email."
	// A paraphrase, not a copy: the reply is the model's own wording, and it is
	// sent because every fact quotes the approved entry and survives verification.
	e.model.response = agentstest.Reply("answer",
		agentstest.Courtesy("Hi Ada, thanks for asking!"),
		agentstest.Fact("For a quote we need to know the product, the quantity, and a contact email.", e.knowledgeID, quote))
	// The Agent may only cite knowledge it retrieved through its search tool.
	e.model.toolCalls = []runtime.ToolCall{{ID: "find-quote-faq", Name: "knowledge_search", Arguments: json.RawMessage(`{"query":"quotes require"}`)}}
	e.receive(t, "quote-1@example.test", "Quote requests", "What do you need for a quote?")
	e.workerPass(t)
	e.workerPass(t) // a later tick must not answer the same message again
	e.wantOneReply(t, "quote-1@example.test", "Re: Quote requests", "For a quote we need to know the product, the quantity, and a contact email.")
}

func TestIntegrationAFabricatedFactIsHeldNotEmailed(t *testing.T) {
	e := newEmailScenario(t)
	const quote = "Quotes require product, quantity, and a contact email."
	e.model.response = agentstest.Reply("answer",
		agentstest.Fact("Quotes need a product and quantity, and we reply within 2 hours.", e.knowledgeID, quote))
	e.model.toolCalls = []runtime.ToolCall{{ID: "find-quote-faq", Name: "knowledge_search", Arguments: json.RawMessage(`{"query":"quotes require"}`)}}
	e.receive(t, "quote-2@example.test", "Quote requests", "How fast do you reply to quote requests?")
	e.workerPass(t)
	if sent := e.box.Sent(); len(sent) != 0 {
		t.Fatalf("a reply with an invented figure was emailed: %s", sent[0].Raw)
	}
	e.wantHeld(t, "quote-2@example.test", "new_fact")
}

func TestIntegrationAReplyTheVerifierRejectsIsHeldNotEmailed(t *testing.T) {
	e := newEmailScenario(t)
	const quote = "Quotes require product, quantity, and a contact email."
	e.verifier.reject = "the quote says nothing about discounts"
	e.model.response = agentstest.Reply("answer", agentstest.Fact("Quotes need a product, a quantity and an email.", e.knowledgeID, quote))
	e.model.toolCalls = []runtime.ToolCall{{ID: "find-quote-faq", Name: "knowledge_search", Arguments: json.RawMessage(`{"query":"quotes require"}`)}}
	e.receive(t, "quote-3@example.test", "Quote requests", "Is there a bulk discount on quotes?")
	e.workerPass(t)
	if sent := e.box.Sent(); len(sent) != 0 {
		t.Fatalf("a reply that failed verification was emailed: %s", sent[0].Raw)
	}
	e.wantHeld(t, "quote-3@example.test", "claim_not_supported")
}

func TestIntegrationUngroundedEmailGetsTeamHandoffAcknowledgement(t *testing.T) {
	e := newEmailScenario(t)
	e.model.response = agentstest.Handoff()
	e.receive(t, "hours-1@example.test", "Warehouse hours", "When is the warehouse open on Sundays?")
	e.workerPass(t)
	e.workerPass(t)
	e.wantOneReply(t, "hours-1@example.test", "Re: Warehouse hours", "A teammate will follow up.")
}

// wantHeld asserts the customer's message has a draft that was not queued, and
// that the grounding record names the reason.
func (e *emailScenario) wantHeld(t *testing.T, messageID, holdCode string) {
	t.Helper()
	var state, code string
	err := e.db.Pool.QueryRow(context.Background(), `SELECT d.auto_reply_state,COALESCE(d.grounding->'hold'->>'code','') FROM drafts d JOIN messages m ON m.id=d.source_message_id WHERE m.org_id=$1::uuid AND m.internet_message_id IN ($2,$3)`, e.org, messageID, "<"+messageID+">").Scan(&state, &code)
	if err != nil {
		t.Fatalf("load draft: %v", err)
	}
	if state != "skipped" || code != holdCode {
		t.Fatalf("draft state=%q hold=%q, want skipped with %q", state, code, holdCode)
	}
}

func TestIntegrationEmailPredatingConnectionIsNotAnswered(t *testing.T) {
	e := newEmailScenario(t)
	e.model.response = agentstest.Handoff()
	if err := e.box.Deliver(mailsandbox.Message{ID: "old-1@example.test", From: "Ada <ada@example.test>", Subject: "Old thread", Body: "Hello?", Date: time.Now().Add(-48 * time.Hour)}); err != nil {
		t.Fatal(err)
	}
	e.workerPass(t)
	if sent := e.box.Sent(); len(sent) != 0 {
		t.Fatalf("answered %d messages that predate the connection", len(sent))
	}
}
