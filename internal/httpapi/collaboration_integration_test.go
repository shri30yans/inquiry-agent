//go:build integration

package httpapi

import (
	"context"
	"testing"

	"github.com/zyphrlabs/inquiry-agent/internal/conversations"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

func TestIntegrationInboxPriorityMentionsAndPerUserReads(t *testing.T) {
	fx := newReplyFixture(t)
	ctx := context.Background()
	conversationID := fx.conversations[0]
	other := newClient(t, fx.client.base)
	otherSession := createAccountSession(t, other, uniqueEmail(t, "collab-member"), "Collaboration member")
	userID := otherSession.User.ID
	fx.f.Exec(t, ctx, `INSERT INTO organization_memberships(org_id,user_id,role,status) VALUES($1::uuid,$2::uuid,'agent','active')`, fx.org, userID)
	path := "/api/conversations/" + conversationID
	if code := fx.client.do("PATCH", path+"?org="+fx.org, map[string]any{"priority": "urgent"}, nil); code != 200 {
		t.Fatalf("set priority: %d", code)
	}
	var activityCount int
	if err := fx.f.Pool.QueryRow(ctx, `SELECT count(*) FROM conversation_activity_events WHERE org_id=$1::uuid AND conversation_id=$2::uuid AND kind='priority_changed'`, fx.org, conversationID).Scan(&activityCount); err != nil || activityCount != 1 {
		t.Fatalf("priority event: %d %v", activityCount, err)
	}
	input := map[string]any{"client_request_id": ids.New(), "body": "Please review this handoff.", "mentioned_user_ids": []string{userID}}
	notePath := path + "/notes?org=" + fx.org
	var note conversations.ConversationNote
	if code := fx.client.do("POST", notePath, input, &note); code != 201 || len(note.MentionedUserIDs) != 1 || note.MentionedUserIDs[0] != userID {
		t.Fatalf("mention save: %d %+v", code, note)
	}
	var count int
	if err := fx.f.Pool.QueryRow(ctx, `SELECT count(*) FROM notifications WHERE org_id=$1::uuid AND user_id=$2::uuid AND conversation_id=$3::uuid AND notification_key LIKE 'note_mention:%'`, fx.org, userID, conversationID).Scan(&count); err != nil || count != 1 {
		t.Fatalf("mention notification: %d %v", count, err)
	}
	if code := fx.client.do("POST", notePath, input, nil); code != 200 {
		t.Fatalf("idempotent note retry: %d", code)
	}
	changedMentions := map[string]any{"client_request_id": input["client_request_id"], "body": input["body"], "mentioned_user_ids": []string{}}
	if code := fx.client.do("POST", notePath, changedMentions, nil); code != 409 {
		t.Fatalf("changed mentions on retry: %d", code)
	}
	if err := fx.f.Pool.QueryRow(ctx, `SELECT count(*) FROM notifications WHERE org_id=$1::uuid AND user_id=$2::uuid AND conversation_id=$3::uuid AND notification_key LIKE 'note_mention:%'`, fx.org, userID, conversationID).Scan(&count); err != nil || count != 1 {
		t.Fatalf("duplicate notification: %d %v", count, err)
	}
	outsider := newClient(t, fx.client.base)
	outsideSession := createAccountSession(t, outsider, uniqueEmail(t, "collab-outsider"), "Outside member")
	foreignInput := map[string]any{"client_request_id": ids.New(), "body": "Must not notify across tenants.", "mentioned_user_ids": []string{outsideSession.User.ID}}
	if code := fx.client.do("POST", notePath, foreignInput, nil); code != 403 {
		t.Fatalf("cross-tenant mention accepted: %d", code)
	}
	// Reading the thread advances only the actor's receipt. A later inbound message
	// makes it unread again without changing another member's receipt.
	var detail conversationDetail
	if code := fx.client.do("GET", path+"?org="+fx.org, nil, &detail); code != 200 || detail.Priority != "urgent" || detail.Reopened {
		t.Fatalf("read thread: %d %+v", code, detail)
	}
	if _, err := fx.f.Pool.Exec(ctx, `INSERT INTO messages(org_id,conversation_id,account_id,direction,channel,from_addr,body_text,sent_at) SELECT org_id,id,account_id,'inbound',channel,'+15550000000','New customer reply',now() FROM conversations WHERE id=$1::uuid`, conversationID); err != nil {
		t.Fatal(err)
	}
	var summaries []conversationSummary
	if code := fx.client.do("GET", "/api/conversations?org="+fx.org, nil, &summaries); code != 200 {
		t.Fatalf("list conversations: %d", code)
	}
	var summary *conversationSummary
	for i := range summaries {
		if summaries[i].ID == conversationID {
			summary = &summaries[i]
			break
		}
	}
	if summary == nil || !summary.Unread || summary.Priority != "urgent" {
		t.Fatalf("per-user unread list: %+v", summaries)
	}
}
