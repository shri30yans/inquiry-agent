//go:build integration

package scenarios

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
	"github.com/zyphrlabs/inquiry-agent/internal/presence"
	"github.com/zyphrlabs/inquiry-agent/internal/website"
)

func TestIntegrationAnonymousVisitorResumesAndCrossTenantTokenIsRejected(t *testing.T) {
	f := newScenario(t)
	session := f.newSession(t)
	first := f.inbound(t, session, ids.New(), "I have a question about quotes.")
	var resumed website.WebsiteSession
	if code := f.websiteCall(t, http.MethodPost, "/sessions", "", map[string]string{"token": session.Token}, &resumed); code != http.StatusCreated {
		t.Fatalf("resume session: %d", code)
	}
	if resumed.Token != session.Token || resumed.ConversationID != session.ConversationID {
		t.Fatalf("resume lost visitor state: %+v", resumed)
	}
	page := f.history(t, resumed)
	if len(page.Messages) != 1 || page.Messages[0].ID != first.ID {
		t.Fatalf("resumed history changed: %+v", page.Messages)
	}
	if code := f.adminCall(t, http.MethodPost, "/api/conversations/"+session.ConversationID+"/reply", map[string]string{"client_request_id": ids.New(), "body": "A teammate can help with the quote."}, nil); code != http.StatusOK {
		t.Fatalf("complete anonymous conversation: %d", code)
	}
	page = f.history(t, resumed)
	if len(page.Messages) != 2 || page.Messages[1].Direction != "outbound" {
		t.Fatalf("anonymous visitor could not complete a chat: %+v", page.Messages)
	}
	var personalData int
	if err := f.db.Pool.QueryRow(context.Background(), `SELECT count(*) FROM customer_identities i JOIN conversations c ON c.customer_id=i.customer_id WHERE c.id=$1::uuid AND i.kind IN ('email','phone')`, session.ConversationID).Scan(&personalData); err != nil {
		t.Fatal(err)
	}
	if personalData != 0 {
		t.Fatalf("anonymous conversation acquired %d personal identities", personalData)
	}
	var secret map[string]string
	if code := f.adminCall(t, http.MethodPost, "/api/channels/"+f.channel+"/website-identity-secret", map[string]any{}, &secret); code != http.StatusCreated || secret["secret"] == "" {
		t.Fatalf("create host identity secret: %d", code)
	}
	signedSession := f.newSession(t)
	payload, err := json.Marshal(map[string]any{"external_id": "signed-visitor-1", "email": "signed@example.test", "name": "Signed Visitor", "expires_at": time.Now().Add(time.Minute).Unix()})
	if err != nil {
		t.Fatal(err)
	}
	claim := base64.RawURLEncoding.EncodeToString(payload)
	mac := hmac.New(sha256.New, []byte(secret["secret"]))
	_, _ = mac.Write([]byte(claim))
	assertion := map[string]string{"claim": claim, "signature": hex.EncodeToString(mac.Sum(nil))}
	var identityResult map[string]string
	if code := f.websiteCall(t, http.MethodPost, "/identity", signedSession.Token, assertion, &identityResult); code != http.StatusOK || identityResult["provenance"] != "verified_by_site" {
		t.Fatalf("assert signed host identity: %d %+v", code, identityResult)
	}
	if code := f.adminCall(t, http.MethodPatch, "/api/conversations/"+signedSession.ConversationID, map[string]any{"status": "needs_attention", "human_takeover": true}, nil); code != http.StatusOK {
		t.Fatalf("take over signed visitor: %d", code)
	}
	signedHistory := f.history(t, signedSession)
	for _, message := range signedHistory.Messages {
		if message.Kind == "contact_request" {
			t.Fatalf("signed identity produced a contact request: %+v", message.ContactRequest)
		}
	}
	available := f.newSession(t)
	if code := f.adminCall(t, http.MethodPatch, "/api/conversations/"+available.ConversationID, map[string]any{"status": "needs_attention", "human_takeover": true}, nil); code != http.StatusOK {
		t.Fatalf("take over visitor while teammate available: %d", code)
	}
	availableHistory := f.history(t, available)
	for _, message := range availableHistory.Messages {
		if message.Kind == "contact_request" {
			t.Fatalf("available teammate still produced a contact request: %+v", message.ContactRequest)
		}
	}
	offline := f.newSession(t)
	if err := f.api.Presence.SetStatus(context.Background(), f.org, f.actor, presence.Away); err != nil {
		t.Fatalf("set team away before handoff: %v", err)
	}
	if code := f.adminCall(t, http.MethodPatch, "/api/conversations/"+offline.ConversationID, map[string]any{"status": "needs_attention", "human_takeover": true}, nil); code != http.StatusOK {
		t.Fatalf("take over visitor with no teammate available: %d", code)
	}
	requestHistory := f.history(t, offline)
	if len(requestHistory.Messages) != 1 || requestHistory.Messages[0].Kind != "contact_request" {
		t.Fatalf("expected one skippable contact request: %+v", requestHistory.Messages)
	}
	if requestHistory.Messages[0].ContactRequest == nil || len(requestHistory.Messages[0].ContactRequest.Fields) == 0 {
		t.Fatalf("contact request is not skippable: %+v", requestHistory.Messages[0])
	}
	if code := f.websiteCall(t, http.MethodPost, "/contact-request", offline.Token, map[string]string{"action": "skip"}, nil); code != http.StatusNoContent {
		t.Fatalf("skip contact request: %d", code)
	}
	requestHistory = f.history(t, offline)
	if len(requestHistory.Messages) != 1 || requestHistory.Messages[0].ContactRequest == nil || requestHistory.Messages[0].ContactRequest.State != "skipped" {
		t.Fatalf("skipped contact request reappeared as pending: %+v", requestHistory.Messages)
	}
	other := newScenario(t)
	if code := other.websiteCall(t, http.MethodGet, "/messages", session.Token, nil, nil); code != http.StatusUnauthorized {
		t.Fatalf("cross-tenant visitor token accepted: %d", code)
	}
}
