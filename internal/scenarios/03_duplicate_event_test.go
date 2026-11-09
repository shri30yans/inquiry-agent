//go:build integration

package scenarios

import (
	"context"
	"net/http"
	"testing"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

func TestIntegrationDuplicateInboundCreatesOneMessageAndReply(t *testing.T) {
	f := newScenario(t)
	session := f.newSession(t)
	body := map[string]string{"client_request_id": ids.New(), "body": "What is the quote process?"}
	var first, replay map[string]any
	if code := f.websiteCall(t, http.MethodPost, "/messages", session.Token, body, &first); code != http.StatusCreated {
		t.Fatalf("first inbound: %d", code)
	}
	if code := f.websiteCall(t, http.MethodPost, "/messages", session.Token, body, &replay); code != http.StatusOK {
		t.Fatalf("duplicate inbound: %d", code)
	}
	if first["id"] != replay["id"] {
		t.Fatalf("duplicate returned different message IDs: %v / %v", first["id"], replay["id"])
	}
	if _, err := f.api.AgentTester.GeneratePending(context.Background(), 5); err != nil {
		t.Fatalf("generate reply: %v", err)
	}
	var messages, drafts int
	if err := f.db.Pool.QueryRow(context.Background(), `SELECT count(*) FROM messages WHERE conversation_id=$1::uuid AND direction='inbound'`, session.ConversationID).Scan(&messages); err != nil {
		t.Fatal(err)
	}
	if err := f.db.Pool.QueryRow(context.Background(), `SELECT count(*) FROM drafts WHERE conversation_id=$1::uuid`, session.ConversationID).Scan(&drafts); err != nil {
		t.Fatal(err)
	}
	if messages != 1 || drafts != 1 {
		t.Fatalf("idempotency produced %d inbound messages and %d reply drafts, want one each", messages, drafts)
	}
	reply := map[string]string{"client_request_id": ids.New(), "body": "I can help with the quote."}
	for attempt := 0; attempt < 2; attempt++ {
		if code := f.adminCall(t, http.MethodPost, "/api/conversations/"+session.ConversationID+"/reply", reply, nil); code != http.StatusOK {
			t.Fatalf("publish/replay reply %d: %d", attempt, code)
		}
	}
	var outbound int
	if err := f.db.Pool.QueryRow(context.Background(), `SELECT count(*) FROM messages WHERE conversation_id=$1::uuid AND direction='outbound'`, session.ConversationID).Scan(&outbound); err != nil {
		t.Fatal(err)
	}
	if outbound != 1 {
		t.Fatalf("duplicate inbound processing produced %d replies, want one", outbound)
	}
}
