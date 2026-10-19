//go:build integration

package channelsync

import (
	"context"
	"encoding/json"
	"github.com/zyphrlabs/inquiry-agent/internal/conversations"
	"github.com/zyphrlabs/inquiry-agent/internal/delivery"
	"strconv"
	"testing"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/integrations/messaging"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/clock"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/dbtest"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

type whatsappFixture struct {
	f             *dbtest.Fixture
	ingestor      *WhatsAppIngestor
	orgID         string
	accountID     string
	phoneID       string
	ctx           context.Context
	statusService *delivery.WhatsAppStatusService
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
	fx.statusService, err = delivery.NewWhatsAppStatusService(f.DB, clock.Real{})
	if err != nil {
		t.Fatalf("NewWhatsAppStatusService: %v", err)
	}
	fx.ingestor, err = NewWhatsAppIngestor(f.DB, clock.Real{}, conversations.NewIngest(nil, 0, nil), fx.statusService)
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

func (fx *whatsappFixture) delivery(providerMessageID, state string, at time.Time) messaging.WebhookBatch {
	status := messaging.StatusOther
	switch state {
	case "sent":
		status = messaging.StatusSent
	case "delivered":
		status = messaging.StatusDelivered
	case "read":
		status = messaging.StatusRead
	case "failed":
		status = messaging.StatusFailed
	}
	payload, _ := json.Marshal(struct {
		ID        string `json:"id"`
		Recipient string `json:"recipient_id"`
		Status    string `json:"status"`
		Timestamp string `json:"timestamp"`
		Errors    []struct {
			Code    int    `json:"code"`
			Title   string `json:"title"`
			Message string `json:"message"`
		} `json:"errors,omitempty"`
	}{ID: providerMessageID, Recipient: "919800000001", Status: state, Timestamp: strconv.FormatInt(at.Unix(), 10)})
	update := &messaging.StatusUpdate{ProviderMessageID: providerMessageID, Status: status, Timestamp: at}
	if state == "failed" {
		update.ProviderErrorCode = 131021
		update.Detail = "Message undeliverable"
		payload, _ = json.Marshal(struct {
			ID        string `json:"id"`
			Recipient string `json:"recipient_id"`
			Status    string `json:"status"`
			Timestamp string `json:"timestamp"`
			Errors    []struct {
				Code    int    `json:"code"`
				Title   string `json:"title"`
				Message string `json:"message"`
			} `json:"errors"`
		}{ID: providerMessageID, Recipient: "919800000001", Status: state, Timestamp: strconv.FormatInt(at.Unix(), 10), Errors: []struct {
			Code    int    `json:"code"`
			Title   string `json:"title"`
			Message string `json:"message"`
		}{{Code: 131021, Title: "Recipient phone number not in service", Message: "Message undeliverable"}}})
	}
	return messaging.WebhookBatch{Events: []messaging.WebhookEvent{{
		AccountKey: fx.phoneID,
		DeliveryID: providerMessageID + ":" + state,
		Type:       "message.status",
		Payload:    payload,
		Status:     update,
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

func TestIntegrationWhatsAppInboundReopensCustomerWaitingConversation(t *testing.T) {
	fx := newWhatsAppFixture(t)
	for _, item := range []struct {
		status        string
		wantStatus    string
		humanTakeover bool
	}{{"waiting_customer", "open", false}, {"resolved", "open", false}, {"archived", "open", false}, {"pending_approval", "open", false}, {"needs_attention", "needs_attention", true}} {
		t.Run(item.status, func(t *testing.T) {
			conversationID, threadID := ids.New(), "inbound-"+ids.New()
			fx.f.Exec(t, fx.ctx, `INSERT INTO conversations (id,org_id,account_id,channel,provider_thread_id,status,human_takeover,resolved_at) VALUES ($1::uuid,$2::uuid,$3::uuid,'whatsapp',$4,$5,$6,CASE WHEN $5='resolved' THEN now() ELSE NULL END)`, conversationID, fx.orgID, fx.accountID, threadID, item.status, item.humanTakeover)
			wamid := "wamid.LIFECYCLE." + ids.New()
			batch := fx.inbound(wamid, "checking back")
			batch.Events[0].Message.ConversationID = threadID
			if err := fx.ingestor.ProcessWebhookBatch(fx.ctx, batch); err != nil {
				t.Fatalf("ProcessWebhookBatch: %v", err)
			}
			var status string
			var humanTakeover, resolvedAtPresent bool
			if err := fx.f.Pool.QueryRow(fx.ctx, `SELECT status,human_takeover,resolved_at IS NOT NULL FROM conversations WHERE id=$1::uuid`, conversationID).Scan(&status, &humanTakeover, &resolvedAtPresent); err != nil {
				t.Fatalf("load conversation: %v", err)
			}
			if status != item.wantStatus || humanTakeover != item.humanTakeover || (item.wantStatus == "open" && resolvedAtPresent) {
				t.Fatalf("conversation = (%q,takeover=%v,resolved=%v), want (%q,takeover=%v,resolved=false)", status, humanTakeover, resolvedAtPresent, item.wantStatus, item.humanTakeover)
			}

			if item.status == "resolved" {
				fx.f.Exec(t, fx.ctx, `UPDATE conversations SET status='resolved',resolved_at=now() WHERE id=$1::uuid`, conversationID)
				if err := fx.ingestor.ProcessWebhookBatch(fx.ctx, batch); err != nil {
					t.Fatalf("duplicate ProcessWebhookBatch: %v", err)
				}
				if err := fx.f.Pool.QueryRow(fx.ctx, `SELECT status FROM conversations WHERE id=$1::uuid`, conversationID).Scan(&status); err != nil {
					t.Fatalf("load conversation after duplicate: %v", err)
				}
				if status != "resolved" {
					t.Fatalf("duplicate inbound changed lifecycle status to %q, want resolved", status)
				}
			}
		})
	}
}

func TestIntegrationWhatsAppStatusIsReplayedAfterSendFinalization(t *testing.T) {
	fx := newWhatsAppFixture(t)
	ctx := fx.ctx
	conversationID, messageID := ids.New(), ids.New()
	providerMessageID := "wamid.REPLAY." + ids.New()
	fx.f.Exec(t, ctx, `INSERT INTO conversations (id,org_id,account_id,channel,provider_thread_id) VALUES ($1::uuid,$2::uuid,$3::uuid,'whatsapp',$4)`, conversationID, fx.orgID, fx.accountID, "replay-"+conversationID)
	fx.f.Exec(t, ctx, `INSERT INTO messages (id,org_id,conversation_id,account_id,direction,channel,body_text,delivery_status,sent_at) VALUES ($1::uuid,$2::uuid,$3::uuid,$4::uuid,'outbound','whatsapp','reply','queued',now())`, messageID, fx.orgID, conversationID, fx.accountID)

	event := fx.delivery(providerMessageID, "delivered", time.Now().UTC())
	if err := fx.ingestor.ProcessWebhookBatch(ctx, event); err != nil {
		t.Fatalf("ProcessWebhookBatch before finalizer: %v", err)
	}
	var eventStatus, lastError string
	if err := fx.f.Pool.QueryRow(ctx, `SELECT status,last_error FROM provider_events WHERE org_id=$1::uuid AND delivery_id=$2`, fx.orgID, providerMessageID+":delivered").Scan(&eventStatus, &lastError); err != nil {
		t.Fatalf("load waiting event: %v", err)
	}
	if eventStatus != "received" || lastError != delivery.PendingDeliveryEventError {
		t.Fatalf("unmatched status = (%q, %q), want received and retained for retry", eventStatus, lastError)
	}
	if count, err := fx.statusService.ReplayPendingStatuses(ctx, 10); err != nil || count != 0 {
		t.Fatalf("immediate replay = (%d, %v), want no event before backoff", count, err)
	}
	// The provider id is written by the send finalizer after the callback. This
	// models that race while retaining the original outbound row identity.
	fx.f.Exec(t, ctx, `UPDATE messages SET provider_message_id=$2 WHERE id=$1::uuid`, messageID, providerMessageID)
	time.Sleep(2100 * time.Millisecond)
	if count, err := fx.statusService.ReplayPendingStatuses(ctx, 10); err != nil || count != 1 {
		t.Fatalf("replay after finalizer = (%d, %v), want one event", count, err)
	}
	var deliveryStatus string
	var reconcileRequired bool
	if err := fx.f.Pool.QueryRow(ctx, `SELECT delivery_status,reconcile_required FROM messages WHERE id=$1::uuid`, messageID).Scan(&deliveryStatus, &reconcileRequired); err != nil {
		t.Fatalf("load finalized delivery: %v", err)
	}
	if deliveryStatus != "delivered" || reconcileRequired {
		t.Fatalf("finalized delivery = (%q, reconcile %v), want delivered and resolved", deliveryStatus, reconcileRequired)
	}
	if err := fx.f.Pool.QueryRow(ctx, `SELECT status,payload->>'id' FROM provider_events WHERE org_id=$1::uuid AND delivery_id=$2`, fx.orgID, providerMessageID+":delivered").Scan(&eventStatus, &lastError); err != nil {
		t.Fatalf("load replayed event: %v", err)
	}
	if eventStatus != "processed" || lastError != providerMessageID {
		t.Fatalf("replayed event = (%q, %q), want processed and original raw payload retained", eventStatus, lastError)
	}
	if count, err := fx.statusService.ReplayPendingStatuses(ctx, 10); err != nil || count != 0 {
		t.Fatalf("replay after processing = (%d, %v), want no event", count, err)
	}
}

func TestIntegrationWhatsAppDeliveryEvidenceDoesNotRegress(t *testing.T) {
	fx := newWhatsAppFixture(t)
	ctx := fx.ctx
	conversationID, messageID := ids.New(), ids.New()
	providerMessageID := "wamid.ORDER." + ids.New()
	fx.f.Exec(t, ctx, `INSERT INTO conversations (id,org_id,account_id,channel,provider_thread_id) VALUES ($1::uuid,$2::uuid,$3::uuid,'whatsapp',$4)`, conversationID, fx.orgID, fx.accountID, "order-"+conversationID)
	fx.f.Exec(t, ctx, `INSERT INTO messages (id,org_id,conversation_id,account_id,direction,channel,provider_message_id,body_text,delivery_status,reconcile_required,sent_at) VALUES ($1::uuid,$2::uuid,$3::uuid,$4::uuid,'outbound','whatsapp',$5,'reply','unknown',true,now())`, messageID, fx.orgID, conversationID, fx.accountID, providerMessageID)
	base := time.Now().UTC().Truncate(time.Second)
	for _, item := range []struct {
		state string
		at    time.Time
	}{{"failed", base.Add(30 * time.Second)}, {"delivered", base.Add(10 * time.Second)}, {"read", base.Add(5 * time.Second)}} {
		if err := fx.ingestor.ProcessWebhookBatch(ctx, fx.delivery(providerMessageID, item.state, item.at)); err != nil {
			t.Fatalf("ProcessWebhookBatch(%s): %v", item.state, err)
		}
	}
	var deliveryStatus string
	var reconcileRequired bool
	var detail *string
	if err := fx.f.Pool.QueryRow(ctx, `SELECT delivery_status,reconcile_required,delivery_detail FROM messages WHERE id=$1::uuid`, messageID).Scan(&deliveryStatus, &reconcileRequired, &detail); err != nil {
		t.Fatalf("load delivery: %v", err)
	}
	if deliveryStatus != "read" || reconcileRequired || detail != nil {
		t.Fatalf("delivery after reordered callbacks = (%q, reconcile %v, detail %v), want read with reconciliation and failure detail cleared", deliveryStatus, reconcileRequired, detail)
	}
	if err := fx.ingestor.ProcessWebhookBatch(ctx, fx.delivery(providerMessageID, "read", base.Add(5*time.Second))); err != nil {
		t.Fatalf("duplicate read callback: %v", err)
	}
	if err := fx.f.Pool.QueryRow(ctx, `SELECT delivery_status FROM messages WHERE id=$1::uuid`, messageID).Scan(&deliveryStatus); err != nil {
		t.Fatalf("load delivery after duplicate: %v", err)
	}
	if deliveryStatus != "read" {
		t.Fatalf("delivery after duplicate callback = %q, want read", deliveryStatus)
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
	autoRequest, autoSource, autoDraft, autoMessage := ids.New(), ids.New(), ids.New(), ids.New()
	fx.f.Exec(t, fx.ctx, `INSERT INTO messages(id,org_id,conversation_id,account_id,direction,channel,body_text,sent_at) VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,'inbound','whatsapp','question',now()-interval '30 minutes')`, autoSource, fx.orgID, conversationID, fx.accountID)
	fx.f.Exec(t, fx.ctx, `INSERT INTO drafts(id,org_id,conversation_id,channel,status,body_text,source,content_hash,source_message_id,reply_intent,auto_reply_state,auto_request_id) VALUES($1::uuid,$2::uuid,$3::uuid,'whatsapp','proposed','answer','agent',repeat('0',64),$4::uuid,'answer','sending',$5::uuid)`, autoDraft, fx.orgID, conversationID, autoSource, autoRequest)
	fx.f.Exec(t, fx.ctx, `INSERT INTO messages(id,org_id,conversation_id,account_id,direction,channel,body_text,delivery_status,client_request_id,sent_at,created_at) VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,'outbound','whatsapp','answer','queued',$5::uuid,now(),now()-interval '30 minutes')`, autoMessage, fx.orgID, conversationID, fx.accountID, autoRequest)

	expired, err := delivery.ExpireStalledSends(fx.ctx, fx.f.DB)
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
	var autoState, draftStatus, sentMessageID string
	if err := fx.f.Pool.QueryRow(fx.ctx, `SELECT auto_reply_state,status,sent_message_id::text FROM drafts WHERE id=$1::uuid`, autoDraft).Scan(&autoState, &draftStatus, &sentMessageID); err != nil {
		t.Fatalf("load stalled automatic draft: %v", err)
	}
	if autoState != "unknown" || draftStatus != "cancelled" || sentMessageID != autoMessage {
		t.Fatalf("stalled automatic draft = (%s,%s,%s), want (unknown,cancelled,%s)", autoState, draftStatus, sentMessageID, autoMessage)
	}
}
