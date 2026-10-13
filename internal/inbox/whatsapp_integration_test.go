//go:build integration

package inbox

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/integrations/messaging"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/clock"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/dbtest"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

type whatsappFixture struct {
	f         *dbtest.Fixture
	ingestor  *WhatsAppIngestor
	orgID     string
	accountID string
	phoneID   string
	ctx       context.Context
}

func newWhatsAppFixture(t *testing.T) *whatsappFixture {
	t.Helper()
	f := dbtest.New(t)
	ctx := context.Background()
	suffix, err := ids.RandomToken(8)
	if err != nil {
		t.Fatalf("RandomToken: %v", err)
	}
	fx := &whatsappFixture{f: f, ctx: ctx, orgID: ids.New(), accountID: ids.New(), phoneID: "1" + suffix[:7]}
	f.Exec(t, ctx, `INSERT INTO organizations (id, name, slug, status) VALUES ($1::uuid, 'WhatsApp test', $2, 'active')`, fx.orgID, "wa-"+suffix)
	f.Exec(t, ctx, `
		INSERT INTO channel_accounts (id, org_id, channel, provider, status, display_name, from_address, settings)
		VALUES ($1::uuid, $2::uuid, 'whatsapp', 'whatsapp_cloud', 'active', 'Front desk', '+15550001111', jsonb_build_object('phone_number_id', $3::text))`,
		fx.accountID, fx.orgID, fx.phoneID)
	fx.ingestor, err = NewWhatsAppIngestor(f.DB, clock.Real{})
	if err != nil {
		t.Fatalf("NewWhatsAppIngestor: %v", err)
	}
	return fx
}

func (fx *whatsappFixture) inbound(wamid, text string) messaging.WebhookBatch {
	return messaging.WebhookBatch{Events: []messaging.WebhookEvent{{
		AccountKey: fx.phoneID,
		DeliveryID: wamid + ":message",
		Type:       "message.received",
		Payload:    json.RawMessage(`{"id":"` + wamid + `"}`),
		Message: &messaging.InboundMessage{
			ProviderMessageID: wamid,
			Kind:              messaging.MessageText,
			From:              messaging.Contact{ProviderID: "919800000001", Address: "+919800000001", DisplayName: "Priya"},
			Timestamp:         time.Now(),
			Text:              text,
		},
	}}}
}

func (fx *whatsappFixture) count(t *testing.T, query string, args ...any) int {
	t.Helper()
	var n int
	if err := fx.f.Pool.QueryRow(fx.ctx, query, args...).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	return n
}

// TestIntegrationWhatsAppInboundIsStored exercises the full ingest transaction,
// including the provider event status update that used to fail on a missing
// updated_at column and roll back every inbound message.
func TestIntegrationWhatsAppInboundIsStored(t *testing.T) {
	fx := newWhatsAppFixture(t)
	wamid := "wamid." + ids.New()

	if err := fx.ingestor.ProcessWebhookBatch(fx.ctx, fx.inbound(wamid, "Is the flat still available?")); err != nil {
		t.Fatalf("ProcessWebhookBatch: %v", err)
	}

	if n := fx.count(t, `SELECT count(*) FROM messages WHERE account_id = $1::uuid AND provider_message_id = $2 AND direction = 'inbound'`, fx.accountID, wamid); n != 1 {
		t.Fatalf("stored inbound messages = %d, want 1", n)
	}
	var status string
	if err := fx.f.Pool.QueryRow(fx.ctx, `SELECT status FROM provider_events WHERE org_id = $1::uuid AND delivery_id = $2`, fx.orgID, wamid+":message").Scan(&status); err != nil {
		t.Fatalf("load provider event: %v", err)
	}
	if status != "processed" {
		t.Fatalf("provider event status = %q, want processed", status)
	}

	// A redelivery of the same event is idempotent.
	if err := fx.ingestor.ProcessWebhookBatch(fx.ctx, fx.inbound(wamid, "Is the flat still available?")); err != nil {
		t.Fatalf("redelivery: %v", err)
	}
	if n := fx.count(t, `SELECT count(*) FROM messages WHERE account_id = $1::uuid AND provider_message_id = $2`, fx.accountID, wamid); n != 1 {
		t.Fatalf("messages after redelivery = %d, want 1", n)
	}
	if n := fx.count(t, `SELECT count(*) FROM conversations WHERE account_id = $1::uuid`, fx.accountID); n != 1 {
		t.Fatalf("conversations = %d, want 1", n)
	}
}

func TestIntegrationWhatsAppInboundIgnoredForInactiveAccount(t *testing.T) {
	fx := newWhatsAppFixture(t)
	fx.f.Exec(t, fx.ctx, `UPDATE channel_accounts SET status = 'disabled' WHERE id = $1::uuid`, fx.accountID)
	wamid := "wamid." + ids.New()

	if err := fx.ingestor.ProcessWebhookBatch(fx.ctx, fx.inbound(wamid, "hello")); err != nil {
		t.Fatalf("ProcessWebhookBatch: %v", err)
	}
	if n := fx.count(t, `SELECT count(*) FROM messages WHERE account_id = $1::uuid`, fx.accountID); n != 0 {
		t.Fatalf("messages for a disabled account = %d, want 0", n)
	}
	if n := fx.count(t, `SELECT count(*) FROM provider_events WHERE org_id = $1::uuid AND status = 'ignored'`, fx.orgID); n != 1 {
		t.Fatalf("ignored provider events = %d, want 1", n)
	}
}

func TestIntegrationWhatsAppSenderBecomesLinkedContact(t *testing.T) {
	fx := newWhatsAppFixture(t)
	if err := fx.ingestor.ProcessWebhookBatch(fx.ctx, fx.inbound("wamid."+ids.New(), "first")); err != nil {
		t.Fatalf("ProcessWebhookBatch: %v", err)
	}
	if err := fx.ingestor.ProcessWebhookBatch(fx.ctx, fx.inbound("wamid."+ids.New(), "second")); err != nil {
		t.Fatalf("ProcessWebhookBatch: %v", err)
	}

	var customerID, name, source, verifiedBy string
	err := fx.f.Pool.QueryRow(fx.ctx, `
		SELECT c.id::text, c.display_name, c.source_channel, i.verified_by
		FROM conversations v
		JOIN customers c ON c.id = v.customer_id AND c.org_id = v.org_id
		JOIN customer_identities i ON i.customer_id = c.id
		WHERE v.account_id = $1::uuid`, fx.accountID).Scan(&customerID, &name, &source, &verifiedBy)
	if err != nil {
		t.Fatalf("load linked contact: %v", err)
	}
	if name != "Priya" || source != "whatsapp" || verifiedBy != "provider" {
		t.Fatalf("contact = (%q, %q, %q), want Priya from whatsapp verified by the provider", name, source, verifiedBy)
	}
	if n := fx.count(t, `SELECT count(*) FROM customers WHERE org_id = $1::uuid`, fx.orgID); n != 1 {
		t.Fatalf("contacts after two messages from one sender = %d, want 1", n)
	}
}

func TestIntegrationWhatsAppSenderMatchesManualContact(t *testing.T) {
	fx := newWhatsAppFixture(t)
	manualID := ids.New()
	fx.f.Exec(t, fx.ctx, `INSERT INTO customers (id, org_id, display_name, source_channel) VALUES ($1::uuid, $2::uuid, 'Priya Sharma', 'manual')`, manualID, fx.orgID)
	fx.f.Exec(t, fx.ctx, `
		INSERT INTO customer_identities (org_id, customer_id, kind, value, raw_value, channel, verified_by, verified_at)
		VALUES ($1::uuid, $2::uuid, 'phone', '+919800000001', '+919800000001', 'manual', 'user', now())`, fx.orgID, manualID)

	if err := fx.ingestor.ProcessWebhookBatch(fx.ctx, fx.inbound("wamid."+ids.New(), "hello")); err != nil {
		t.Fatalf("ProcessWebhookBatch: %v", err)
	}
	var linked string
	if err := fx.f.Pool.QueryRow(fx.ctx, `SELECT customer_id::text FROM conversations WHERE account_id = $1::uuid`, fx.accountID).Scan(&linked); err != nil {
		t.Fatalf("load conversation: %v", err)
	}
	if linked != manualID {
		t.Fatalf("conversation linked to %s, want the manual contact %s", linked, manualID)
	}
	if n := fx.count(t, `SELECT count(*) FROM customers WHERE org_id = $1::uuid`, fx.orgID); n != 1 {
		t.Fatalf("contacts = %d, want the manual contact only", n)
	}
}

func TestIntegrationStalledSendsBecomeUnknownForReconciliation(t *testing.T) {
	fx := newWhatsAppFixture(t)
	conversationID := ids.New()
	fx.f.Exec(t, fx.ctx, `INSERT INTO conversations (id, org_id, account_id, channel, provider_thread_id) VALUES ($1::uuid, $2::uuid, $3::uuid, 'whatsapp', $4)`, conversationID, fx.orgID, fx.accountID, "stalled-"+conversationID)
	stalled, fresh := ids.New(), ids.New()
	for _, row := range []struct {
		id  string
		age string
	}{{stalled, "30 minutes"}, {fresh, "1 minute"}} {
		fx.f.Exec(t, fx.ctx, `
			INSERT INTO messages (id, org_id, conversation_id, account_id, direction, channel, body_text, delivery_status, sent_at, created_at)
			VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, 'outbound', 'whatsapp', 'reply', 'queued', now(), now() - $5::interval)`,
			row.id, fx.orgID, conversationID, fx.accountID, row.age)
	}

	expired, err := ExpireStalledSends(fx.ctx, fx.f.DB)
	if err != nil {
		t.Fatalf("ExpireStalledSends: %v", err)
	}
	if expired < 1 {
		t.Fatalf("expired = %d, want at least the stalled send", expired)
	}
	var state string
	var reconcile bool
	if err := fx.f.Pool.QueryRow(fx.ctx, `SELECT delivery_status, reconcile_required FROM messages WHERE id = $1::uuid`, stalled).Scan(&state, &reconcile); err != nil {
		t.Fatalf("load stalled: %v", err)
	}
	if state != "unknown" || !reconcile {
		t.Fatalf("stalled send = (%s, reconcile %v), want unknown and needing reconciliation", state, reconcile)
	}
	if err := fx.f.Pool.QueryRow(fx.ctx, `SELECT delivery_status FROM messages WHERE id = $1::uuid`, fresh).Scan(&state); err != nil {
		t.Fatalf("load fresh: %v", err)
	}
	if state != "queued" {
		t.Fatalf("a send still in progress became %q, want queued", state)
	}
}
