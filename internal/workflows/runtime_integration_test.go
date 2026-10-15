//go:build integration

package workflows

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/dbtest"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

type runtimeFixture struct {
	f              *dbtest.Fixture
	ctx            context.Context
	runtime        *Runtime
	orgID          string
	accountID      string
	conversationID string
	workflowID     string
}

// newRuntimeFixture creates a workspace with one WhatsApp conversation and an
// active automation that escalates every inbound WhatsApp message.
func newRuntimeFixture(t *testing.T) *runtimeFixture {
	t.Helper()
	f := dbtest.New(t)
	ctx := context.Background()
	suffix, err := ids.RandomToken(8)
	if err != nil {
		t.Fatalf("RandomToken: %v", err)
	}
	fx := &runtimeFixture{f: f, ctx: ctx, orgID: ids.New(), accountID: ids.New(), conversationID: ids.New(), workflowID: ids.New()}
	userID, versionID := ids.New(), ids.New()
	f.Exec(t, ctx, `INSERT INTO organizations (id, name, slug, status) VALUES ($1::uuid, 'Runtime test', $2, 'active')`, fx.orgID, "rt-"+suffix)
	f.Exec(t, ctx, `INSERT INTO users (id, email, display_name, auth_subject) VALUES ($1::uuid, $2, 'Publisher', $3)`, userID, "publisher-"+suffix+"@example.com", "integration-"+suffix)
	f.Exec(t, ctx, `
		INSERT INTO channel_accounts (id, org_id, channel, provider, status, from_address, settings)
		VALUES ($1::uuid, $2::uuid, 'whatsapp', 'whatsapp_cloud', 'active', '+15550002222', jsonb_build_object('phone_number_id', $3::text))`, fx.accountID, fx.orgID, "rt-"+suffix)
	f.Exec(t, ctx, `
		INSERT INTO conversations (id, org_id, account_id, channel, provider_thread_id)
		VALUES ($1::uuid, $2::uuid, $3::uuid, 'whatsapp', $4)`, fx.conversationID, fx.orgID, fx.accountID, "thread-"+suffix)

	definition, err := json.Marshal(Definition{
		Schema:    Schema,
		Trigger:   Trigger{Type: "inbound_message", Channels: []string{"whatsapp"}},
		MatchMode: "all",
		Actions:   []Action{{Key: "escalate", Type: "escalate_conversation", Reason: "Every WhatsApp message needs a person"}},
	})
	if err != nil {
		t.Fatalf("marshal definition: %v", err)
	}
	publishedAt := time.Now().Add(-2 * time.Hour)
	f.Exec(t, ctx, `INSERT INTO workflows (id, org_id, name) VALUES ($1::uuid, $2::uuid, 'Escalate WhatsApp')`, fx.workflowID, fx.orgID)
	f.Exec(t, ctx, `
		INSERT INTO workflow_versions (id, org_id, workflow_id, version, definition, checksum, status, published_by, published_at)
		VALUES ($1::uuid, $2::uuid, $3::uuid, 1, $4::jsonb, repeat('a', 64), 'published', $5::uuid, $6)`,
		versionID, fx.orgID, fx.workflowID, string(definition), userID, publishedAt)
	f.Exec(t, ctx, `UPDATE workflows SET status = 'active', current_version_id = $2::uuid, active_since = $3 WHERE id = $1::uuid`, fx.workflowID, versionID, publishedAt)

	fx.runtime, err = NewRuntime(f.DB)
	if err != nil {
		t.Fatalf("NewRuntime: %v", err)
	}
	return fx
}

func (fx *runtimeFixture) inbound(t *testing.T, receivedAt time.Time) string {
	t.Helper()
	id := ids.New()
	fx.f.Exec(t, fx.ctx, `
		INSERT INTO messages (id, org_id, conversation_id, account_id, direction, channel, provider_message_id, body_text, sent_at, received_at)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, 'inbound', 'whatsapp', $5, 'hello', $6, $6)`,
		id, fx.orgID, fx.conversationID, fx.accountID, "wamid."+id, receivedAt)
	return id
}

func (fx *runtimeFixture) runFor(t *testing.T, messageID string) (status string, found bool) {
	t.Helper()
	err := fx.f.Pool.QueryRow(fx.ctx, `SELECT status FROM workflow_runs WHERE workflow_id = $1::uuid AND source_message_id = $2::uuid`, fx.workflowID, messageID).Scan(&status)
	if err != nil {
		return "", false
	}
	return status, true
}

func TestIntegrationResumedAutomationSkipsMessagesReceivedWhilePaused(t *testing.T) {
	fx := newRuntimeFixture(t)
	beforePause := fx.inbound(t, time.Now().Add(-90*time.Minute))
	if _, err := fx.runtime.RunPending(fx.ctx, 50); err != nil {
		t.Fatalf("RunPending: %v", err)
	}
	if status, ok := fx.runFor(t, beforePause); !ok || status != "completed" {
		t.Fatalf("run for message received while active = %q (found %v), want completed", status, ok)
	}

	// Pause, receive a message, then resume as the HTTP handler does.
	fx.f.Exec(t, fx.ctx, `UPDATE workflows SET status = 'paused' WHERE id = $1::uuid`, fx.workflowID)
	whilePaused := fx.inbound(t, time.Now().Add(-30*time.Minute))
	fx.f.Exec(t, fx.ctx, `UPDATE workflows SET status = 'active', active_since = now() WHERE id = $1::uuid`, fx.workflowID)
	afterResume := fx.inbound(t, time.Now().Add(time.Second))

	if _, err := fx.runtime.RunPending(fx.ctx, 50); err != nil {
		t.Fatalf("RunPending: %v", err)
	}
	if _, ok := fx.runFor(t, whilePaused); ok {
		t.Fatal("a message received while the automation was paused was processed after resuming")
	}
	if status, ok := fx.runFor(t, afterResume); !ok || status != "completed" {
		t.Fatalf("run for message received after resuming = %q (found %v), want completed", status, ok)
	}
}

func TestIntegrationPausedAutomationDoesNotRun(t *testing.T) {
	fx := newRuntimeFixture(t)
	fx.f.Exec(t, fx.ctx, `UPDATE workflows SET status = 'paused' WHERE id = $1::uuid`, fx.workflowID)
	message := fx.inbound(t, time.Now())

	processed, err := fx.runtime.RunPending(fx.ctx, 50)
	if err != nil {
		t.Fatalf("RunPending: %v", err)
	}
	if processed != 0 {
		t.Fatalf("processed = %d, want 0 while paused", processed)
	}
	if _, ok := fx.runFor(t, message); ok {
		t.Fatal("a paused automation ran")
	}
}

func TestIntegrationPublishedVersionCannotBeDeleted(t *testing.T) {
	fx := newRuntimeFixture(t)
	_, err := fx.f.Pool.Exec(fx.ctx, `DELETE FROM workflow_versions WHERE workflow_id = $1::uuid AND status = 'published'`, fx.workflowID)
	if err == nil {
		t.Fatal("deleting a published version succeeded; it must be refused, not silently skipped")
	}
}
