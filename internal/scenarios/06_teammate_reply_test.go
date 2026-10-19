//go:build integration

package scenarios

import (
	"context"
	"github.com/zyphrlabs/inquiry-agent/internal/agents/agentstest"
	"testing"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

func TestIntegrationTeammateReplyPausesActiveBot(t *testing.T) {
	f := newScenario(t)
	session := f.newSession(t)
	f.model.response = agentstest.Reply("answer", agentstest.Fact("Quotes need a product, a quantity and a contact email.", f.knowledgeID, "Quotes require product, quantity, and a contact email."))
	f.inbound(t, session, ids.New(), "Quotes require product, quantity, and a contact email.")
	if generated, err := f.api.AgentTester.GeneratePending(context.Background(), 1); err != nil || generated != 1 {
		t.Fatalf("generate initial draft: %v", err)
	}
	if sent := f.sendAutomaticReplies(t); sent != 1 {
		var intent, state, body, mode string
		var unanswered []string
		var evidence []byte
		if err := f.db.Pool.QueryRow(context.Background(), `SELECT d.reply_intent,d.auto_reply_state,d.body_text,d.knowledge_context,p.response_mode,d.unanswered_questions FROM drafts d JOIN conversations c ON c.id=d.conversation_id JOIN channel_policy_assignments a ON a.channel_account_id=c.account_id AND a.org_id=c.org_id AND a.is_default JOIN handling_policies p ON p.id=a.handling_policy_id AND p.org_id=a.org_id WHERE c.id=$1::uuid`, session.ConversationID).Scan(&intent, &state, &body, &evidence, &mode, &unanswered); err != nil {
			t.Fatal(err)
		}
		t.Fatalf("automatic bot reply count=%d, want 1; draft=(%s,%s,%s,%q,unanswered=%s) evidence=%s", sent, mode, intent, state, body, unanswered, evidence)
	}
	page := f.history(t, session)
	if len(page.Messages) != 2 || page.Messages[1].Direction != "outbound" {
		t.Fatalf("bot reply was not visible before teammate response: %+v", page.Messages)
	}
	if code := f.adminCall(t, "POST", "/api/conversations/"+session.ConversationID+"/reply", map[string]string{"client_request_id": ids.New(), "body": "A teammate is reviewing your quote."}, nil); code != 200 {
		t.Fatalf("teammate reply: %d", code)
	}
	f.inbound(t, session, ids.New(), "Any update?")
	created, err := f.api.AgentTester.GeneratePending(context.Background(), 5)
	if err != nil {
		t.Fatalf("generate after teammate reply: %v", err)
	}
	if created != 0 {
		t.Fatalf("bot generated %d drafts after teammate reply", created)
	}
}
