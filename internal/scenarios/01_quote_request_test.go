//go:build integration

package scenarios

import (
	"context"
	"encoding/json"
	"github.com/zyphrlabs/inquiry-agent/internal/agents/agentstest"
	"net/http"
	"testing"

	"github.com/zyphrlabs/inquiry-agent/internal/agents"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
	"github.com/zyphrlabs/inquiry-agent/internal/runtime"
)

func TestIntegrationQuoteRequestCollectsMissingTypedFields(t *testing.T) {
	f := newScenario(t)
	session := f.newSession(t)
	state, err := f.api.AgentManager.Get(context.Background(), f.org, f.agentID)
	if err != nil {
		t.Fatal(err)
	}
	state, err = f.api.AgentManager.Update(context.Background(), f.org, f.agentID, f.actor, state.Revision, state.Name, state.Instructions, state.SafetyRules,
		[]agents.QualificationField{{Key: "email", Label: "Work email", Type: "email", Required: true}})
	if err != nil {
		t.Fatalf("configure qualification fields: %v", err)
	}
	if _, err := f.api.AgentManager.Publish(context.Background(), f.org, f.agentID, f.actor, state.Revision); err != nil {
		t.Fatalf("publish qualification fields: %v", err)
	}
	f.model.response = agentstest.Reply("clarification", agentstest.Question("I can prepare that quote. What quantity and email should I use?"))
	f.model.toolCalls = []runtime.ToolCall{{ID: "request-email", Name: "request_contact_fields", Arguments: json.RawMessage(`{"fields":["email"]}`)}}
	f.inbound(t, session, ids.New(), "Please quote 40 units of your sample part.")
	if _, err := f.api.AgentTester.GeneratePending(context.Background(), 1); err != nil {
		t.Fatalf("generate reply: %v", err)
	}
	page := f.history(t, session)
	if len(page.Messages) < 1 || page.Messages[0].Direction != "inbound" {
		t.Fatalf("unexpected visitor history: %+v", page.Messages)
	}
	var requests int
	if err := f.db.Pool.QueryRow(context.Background(), `SELECT count(*) FROM messages WHERE conversation_id=$1::uuid AND kind='contact_request'`, session.ConversationID).Scan(&requests); err != nil {
		t.Fatal(err)
	}
	if requests != 1 {
		t.Fatalf("missing typed qualification request: got %d contact_request messages; current reply path has not connected playbook fields to website contact capture", requests)
	}
	if code := f.websiteCall(t, http.MethodPost, "/contact-request", session.Token, map[string]any{"action": "answer", "fields": map[string]any{"email": "buyer@example.test"}}, nil); code != http.StatusNoContent {
		t.Fatalf("answer contact request: %d", code)
	}
	var contactFields int
	if err := f.db.Pool.QueryRow(context.Background(), `SELECT count(*) FROM customer_identities i JOIN conversations c ON c.customer_id=i.customer_id AND c.org_id=i.org_id WHERE c.org_id=$1::uuid AND c.id=$2::uuid AND i.kind='email' AND i.value='buyer@example.test' AND i.verified_by='self-reported'`, f.org, session.ConversationID).Scan(&contactFields); err != nil {
		t.Fatal(err)
	}
	if contactFields != 1 {
		t.Fatalf("email was not stored as a typed contact field: %d", contactFields)
	}
	var typedValue string
	if err := f.db.Pool.QueryRow(context.Background(), `SELECT fv.value::text FROM contact_field_values fv JOIN conversations c ON c.customer_id=fv.contact_id AND c.org_id=fv.org_id WHERE c.org_id=$1::uuid AND c.id=$2::uuid AND fv.field_key='email' AND fv.field_type='email' AND fv.provenance='self-reported'`, f.org, session.ConversationID).Scan(&typedValue); err != nil {
		t.Fatal(err)
	}
	if typedValue != `"buyer@example.test"` {
		t.Fatalf("qualification email value = %s", typedValue)
	}
}
