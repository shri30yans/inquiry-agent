//go:build integration

package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/zyphrlabs/inquiry-agent/internal/conversations"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/config"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/dbtest"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

func TestIntegrationPrivateNotesAreDurableIdempotentAndTenantScoped(t *testing.T) {
	f := dbtest.New(t)
	ctx := context.Background()
	app := newIntegrationServer(t, f.DB, config.Config{Mode: config.ModeDevelopment, Files: config.Files{Root: t.TempDir()}})
	ts := httptest.NewServer(app.Handler())
	t.Cleanup(ts.Close)
	owner := newClient(t, ts.URL)
	ws := createAccountSession(t, owner, uniqueEmail(t, "notes-owner"), "Support owner")
	org := ws.Workspaces[0].ID
	var channel channelCreatedResponse
	if code := owner.do("POST", "/api/channels?org="+org, map[string]any{"channel": "website", "name": "Shop", "settings": map[string]any{"allowed_origins": []string{"https://shop.example.test"}}}, &channel); code != 201 {
		t.Fatalf("channel: %d", code)
	}
	visitor, err := app.website.CreateSession(ctx, channel.ID, "https://shop.example.test")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := app.website.PostMessage(ctx, visitor.Token, "https://shop.example.test", ids.New(), "Hello team"); err != nil {
		t.Fatal(err)
	}
	path := "/api/conversations/" + visitor.ConversationID + "/notes?org=" + org
	// An agent, not merely an administrator, can collaborate.
	agent := newClient(t, ts.URL)
	agentWS := createAccountSession(t, agent, uniqueEmail(t, "notes-agent"), "Support agent")
	f.Exec(t, ctx, `INSERT INTO organization_memberships(org_id,user_id,role,status) VALUES($1::uuid,$2::uuid,'agent','active')`, org, agentWS.User.ID)
	var beforeUnread int
	var beforeStatus string
	if err := f.Pool.QueryRow(ctx, `SELECT unread_count,status FROM conversations WHERE id=$1::uuid`, visitor.ConversationID).Scan(&beforeUnread, &beforeStatus); err != nil {
		t.Fatal(err)
	}
	requestID := ids.New()
	input := map[string]string{"client_request_id": requestID, "body": "  Private: check the invoice before replying.  "}
	var first conversations.ConversationNote
	if code := agent.do("POST", path, input, &first); code != 201 {
		t.Fatalf("add note: %d", code)
	}
	if first.AuthorUserID != agentWS.User.ID || first.AuthorName != "Support agent" || first.Body != "Private: check the invoice before replying." || first.CreatedAt.IsZero() {
		t.Fatalf("note attribution: %+v", first)
	}
	var replay conversations.ConversationNote
	if code := agent.do("POST", path, input, &replay); code != 200 || replay.ID != first.ID {
		t.Fatalf("retry: %d %+v", code, replay)
	}
	input["body"] = "Different payload"
	if code := agent.do("POST", path, input, nil); code != 409 {
		t.Fatalf("request reuse: %d", code)
	}
	// Same UUID from another author is a separate intentional note.
	var ownerNote conversations.ConversationNote
	if code := owner.do("POST", path, input, &ownerNote); code != 201 || ownerNote.ID == first.ID {
		t.Fatalf("author namespace: %d", code)
	}
	for _, body := range []string{"", strings.Repeat("🧭", 5001), "bad\x00text"} {
		if code := agent.do("POST", path, map[string]string{"client_request_id": ids.New(), "body": body}, nil); code != 400 {
			t.Fatalf("invalid body: %d", code)
		}
	}
	if code := agent.do("POST", path, map[string]string{"client_request_id": "broken", "body": "x"}, nil); code != 400 {
		t.Fatalf("invalid request id: %d", code)
	}
	if code := agent.do("POST", path, map[string]any{"client_request_id": ids.New(), "body": "x", "author_user_id": ws.User.ID}, nil); code != 400 {
		t.Fatalf("spoofed author: %d", code)
	}
	var page conversations.NotePage
	if code := agent.do("GET", path+"&limit=1", nil, &page); code != 200 || len(page.Items) != 1 || page.NextCursor == "" {
		t.Fatalf("first page: %d %+v", code, page)
	}
	var second conversations.NotePage
	if code := agent.do("GET", path+"&limit=1&before="+page.NextCursor, nil, &second); code != 200 || len(second.Items) != 1 || second.NextCursor != "" || second.Items[0].ID == page.Items[0].ID {
		t.Fatalf("older page: %d %+v", code, second)
	}
	for _, query := range []string{"&limit=101", "&limit=0", "&before=broken"} {
		if code := agent.do("GET", path+query, nil, nil); code != 400 {
			t.Fatalf("invalid page %q: %d", query, code)
		}
	}
	// Neither a guessed conversation in another tenant nor a forged tenant selector works.
	outsider := newClient(t, ts.URL)
	outside := createAccountSession(t, outsider, uniqueEmail(t, "notes-outside"), "Outsider")
	if code := outsider.do("GET", path, nil, nil); code != 403 {
		t.Fatalf("cross-tenant selector: %d", code)
	}
	otherPath := "/api/conversations/" + visitor.ConversationID + "/notes?org=" + outside.Workspaces[0].ID
	for _, method := range []string{"GET", "POST"} {
		if code := outsider.do(method, otherPath, map[string]string{"client_request_id": ids.New(), "body": "x"}, nil); code != 404 {
			t.Fatalf("foreign conversation %s: %d", method, code)
		}
	}
	// Visitor bearer tokens cannot authenticate the staff endpoint.
	publicClient := newClient(t, ts.URL)
	publicClient.token = visitor.Token
	if code := publicClient.do("GET", path, nil, nil); code != 401 {
		t.Fatalf("visitor token accepted by staff notes: %d", code)
	}
	req, _ := http.NewRequest("GET", ts.URL+"/public/v1/websites/"+channel.ID+"/messages", nil)
	req.Header.Set("Origin", "https://shop.example.test")
	req.Header.Set("Authorization", "Bearer "+visitor.Token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(res.Body)
	res.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != 200 || strings.Contains(string(raw), "Private:") || strings.Contains(string(raw), "Different payload") {
		t.Fatalf("private note leaked: %d %s", res.StatusCode, raw)
	}
	var afterUnread, count int
	var afterStatus string
	if err := f.Pool.QueryRow(ctx, `SELECT unread_count,status,(SELECT count(*) FROM messages WHERE conversation_id=$1::uuid) FROM conversations WHERE id=$1::uuid`, visitor.ConversationID).Scan(&afterUnread, &afterStatus, &count); err != nil {
		t.Fatal(err)
	}
	if afterUnread != beforeUnread || afterStatus != beforeStatus || count != 1 {
		t.Fatalf("notes changed customer work: unread=%d status=%s messages=%d", afterUnread, afterStatus, count)
	}
	// Revoking membership removes write/read access; old attributed notes remain.
	f.Exec(t, ctx, `UPDATE organization_memberships SET status='revoked' WHERE org_id=$1::uuid AND user_id=$2::uuid`, org, agentWS.User.ID)
	if code := agent.do("POST", path, input, nil); code != 403 {
		t.Fatalf("removed member: %d", code)
	}
	if err := f.Pool.QueryRow(ctx, `SELECT count(*) FROM conversation_notes WHERE conversation_id=$1::uuid`, visitor.ConversationID).Scan(&count); err != nil || count != 2 {
		t.Fatalf("attribution retained: %d %v", count, err)
	}
	// The database also rejects a cross-tenant conversation and later modification.
	if _, err := f.Pool.Exec(ctx, `INSERT INTO conversation_notes(org_id,conversation_id,author_user_id,client_request_id,body) VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,'bad')`, outside.Workspaces[0].ID, visitor.ConversationID, outside.User.ID, ids.New()); err == nil {
		t.Fatal("database accepted foreign conversation")
	}
	if _, err := f.Pool.Exec(ctx, `UPDATE conversation_notes SET body='tampered' WHERE id=$1::uuid`, first.ID); err == nil {
		t.Fatal("database accepted note mutation")
	}
}

func TestIntegrationConcurrentNoteRetriesCreateOneRecord(t *testing.T) {
	fx := newReplyFixture(t)
	path := "/api/conversations/" + fx.conversations[0] + "/notes?org=" + fx.org
	const concurrency = 8
	input := map[string]string{"client_request_id": ids.New(), "body": "One durable handoff"}
	results := make(chan struct {
		status int
		id     string
	}, concurrency)
	var wg sync.WaitGroup
	for i := 0; i < concurrency; i++ {
		wg.Go(func() {
			var note conversations.ConversationNote
			code := fx.client.do("POST", path, input, &note)
			results <- struct {
				status int
				id     string
			}{code, note.ID}
		})
	}
	wg.Wait()
	close(results)
	created := 0
	id := ""
	for result := range results {
		if result.status == 201 {
			created++
		} else if result.status != 200 {
			t.Fatalf("concurrent save: %d", result.status)
		}
		if id == "" {
			id = result.id
		}
		if result.id != id {
			t.Fatal("retry produced multiple note identities")
		}
	}
	if created != 1 {
		t.Fatalf("created responses: %d", created)
	}
	var page conversations.NotePage
	if code := fx.client.do("GET", path, nil, &page); code != 200 || len(page.Items) != 1 {
		t.Fatalf("stored notes: %d %+v", code, page)
	}
	// New server/service instance sees the same persisted page (no in-memory store).
	service, err := conversations.NewNoteService(fx.f.DB.Querier(), fx.f.DB)
	if err != nil {
		t.Fatal(err)
	}
	stored, err := service.List(context.Background(), fx.org, fx.conversations[0], "", 30)
	if err != nil {
		t.Fatal(err)
	}
	if raw, _ := json.Marshal(stored.Items); len(stored.Items) != 1 || !strings.Contains(string(raw), id) {
		t.Fatalf("fresh service: %s", raw)
	}
}
