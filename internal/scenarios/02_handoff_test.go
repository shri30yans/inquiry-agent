//go:build integration

package scenarios

import (
	"context"
	"github.com/zyphrlabs/inquiry-agent/internal/agents/agentstest"
	"testing"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

func TestIntegrationAngryDeliveryMessageSendsFixedHandoffAndTakesOver(t *testing.T) {
	f := newScenario(t)
	session := f.newSession(t)
	f.model.response = agentstest.Handoff()
	f.inbound(t, session, ids.New(), "This is ridiculous. My delivery is three days late and nobody has helped me.")
	generated, err := f.api.AgentTester.GeneratePending(context.Background(), 1)
	if err != nil {
		t.Fatalf("generate handoff: %v", err)
	}
	f.sendAutomaticReplies(t)
	if generated != 1 {
		t.Fatalf("expected one handoff decision, got %d", generated)
	}
	var takeover bool
	if err := f.db.Pool.QueryRow(context.Background(), `SELECT human_takeover FROM conversations WHERE id=$1::uuid`, session.ConversationID).Scan(&takeover); err != nil {
		t.Fatal(err)
	}
	if !takeover {
		t.Fatal("angry delivery message did not immediately enter human takeover")
	}
	var summaries, outbound, aiGenerated int
	if err := f.db.Pool.QueryRow(context.Background(), `SELECT count(*) FROM conversation_escalations WHERE conversation_id=$1::uuid AND NULLIF(btrim(reason),'') IS NOT NULL`, session.ConversationID).Scan(&summaries); err != nil {
		t.Fatal(err)
	}
	if err := f.db.Pool.QueryRow(context.Background(), `SELECT count(*),count(*) FILTER (WHERE ai_generated) FROM messages WHERE conversation_id=$1::uuid AND direction='outbound'`, session.ConversationID).Scan(&outbound, &aiGenerated); err != nil {
		t.Fatal(err)
	}
	if summaries != 1 {
		t.Fatalf("handoff summary count=%d, want 1", summaries)
	}
	if outbound != 1 || aiGenerated != 0 {
		t.Fatalf("handoff messages=%d, AI-generated=%d; want one fixed message and no AI-generated messages", outbound, aiGenerated)
	}
	page := f.history(t, session)
	fixedHandoffFound := false
	for _, message := range page.Messages {
		if message.Direction == "outbound" {
			if message.Body != "A teammate will follow up." {
				t.Fatalf("unexpected generated reply during handoff: %+v", message)
			}
			fixedHandoffFound = true
		}
	}
	if !fixedHandoffFound {
		t.Fatalf("fixed handoff acknowledgement missing from conversation history: %+v", page.Messages)
	}
}
