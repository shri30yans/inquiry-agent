//go:build integration

package httpapi

import (
	"context"
	"net/http"
	"testing"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

func TestIntegrationWorkspaceHealthListsWhatNeedsAPerson(t *testing.T) {
	fx := newReplyFixture(t)
	ctx := context.Background()

	var empty workspaceHealth
	if status := fx.client.do("GET", "/api/workspace-health?org="+fx.org, nil, &empty); status != http.StatusOK {
		t.Fatalf("health status = %d", status)
	}
	if len(empty.UncertainReplies) != 0 || len(empty.FailedAutomationRuns) != 0 || len(empty.MailboxSyncProblems) != 0 {
		t.Fatalf("new workspace health = %+v, want nothing to fix", empty)
	}

	uncertain := ids.New()
	fx.f.Exec(t, ctx, `
		INSERT INTO messages (id, org_id, conversation_id, account_id, direction, channel, body_text, delivery_status, reconcile_required, sent_at)
		SELECT $1::uuid, org_id, id, account_id, 'outbound', 'whatsapp', 'reply', 'unknown', true, now() FROM conversations WHERE id = $2::uuid`,
		uncertain, fx.conversations[0])

	var health workspaceHealth
	if status := fx.client.do("GET", "/api/workspace-health?org="+fx.org, nil, &health); status != http.StatusOK {
		t.Fatalf("health status = %d", status)
	}
	if len(health.UncertainReplies) != 1 || health.UncertainReplies[0].MessageID != uncertain || health.UncertainReplies[0].ConversationID != fx.conversations[0] {
		t.Fatalf("uncertain replies = %+v, want the reply awaiting reconciliation", health.UncertainReplies)
	}

	if status := newClient(t, fx.client.base).do("GET", "/api/workspace-health?org="+fx.org, nil, nil); status != http.StatusUnauthorized {
		t.Fatalf("anonymous health status = %d, want 401", status)
	}
}
