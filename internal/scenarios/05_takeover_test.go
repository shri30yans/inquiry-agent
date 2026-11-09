//go:build integration

package scenarios

import (
	"context"
	"testing"

	"github.com/zyphrlabs/inquiry-agent/internal/handling"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

func TestIntegrationTakeoverAfterLongConversationKeepsBotSilent(t *testing.T) {
	f := newScenario(t)
	session := f.newSession(t)
	var lastInbound string
	for i := 0; i < 14; i++ {
		lastInbound = f.inbound(t, session, ids.New(), "Follow-up number "+ids.New()).ID
	}
	if code := f.adminCall(t, "POST", "/api/conversations/"+session.ConversationID+"/reply", map[string]string{"client_request_id": ids.New(), "body": "A teammate is reviewing the long conversation."}, nil); code != 200 {
		t.Fatalf("teammate reply after long conversation: %d", code)
	}
	resolver, err := handling.NewPostgresResolver(f.db.DB.Querier())
	if err != nil {
		t.Fatal(err)
	}
	decision, err := resolver.Resolve(context.Background(), f.org, session.ConversationID, lastInbound)
	if err != nil {
		t.Fatalf("resolve after teammate reply: %v", err)
	}
	if decision.Path != handling.PathTakeover {
		t.Fatalf("resolved path=%q, want takeover", decision.Path)
	}
	f.inbound(t, session, ids.New(), "I still need help.")
	created, err := f.api.AgentTester.GeneratePending(context.Background(), 20)
	if err != nil {
		t.Fatalf("generate after takeover: %v", err)
	}
	if created != 0 {
		t.Fatalf("bot generated %d reply drafts during human takeover", created)
	}
	var takeover bool
	if err := f.db.Pool.QueryRow(context.Background(), `SELECT human_takeover FROM conversations WHERE id=$1::uuid`, session.ConversationID).Scan(&takeover); err != nil {
		t.Fatal(err)
	}
	if !takeover {
		t.Fatal("conversation lost takeover state")
	}
	if code := f.adminCall(t, "PATCH", "/api/conversations/"+session.ConversationID, map[string]any{"status": "open", "human_takeover": false}, nil); code != 200 {
		t.Fatalf("resume bot: %d", code)
	}
	f.inbound(t, session, ids.New(), "The teammate resolved my issue; I have another question.")
	resumed, err := f.api.AgentTester.GeneratePending(context.Background(), 1)
	if err != nil || resumed != 1 {
		t.Fatalf("bot did not resume: generated=%d err=%v", resumed, err)
	}
}
