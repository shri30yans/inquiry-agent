// Package channelsync owns the application boundary between provider events and the
// tenant-scoped conversation store.
package channelsync

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/zyphrlabs/inquiry-agent/internal/conversations"
	"github.com/zyphrlabs/inquiry-agent/internal/integrations/messaging"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/clock"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

const whatsappProvider = "whatsapp_cloud"
const deliveryPendingError = "waiting for outbound message row"

type whatsappMessageHeaders struct {
	MessageKind messaging.MessageKind `json:"message_kind"`
	ParseNote   string                `json:"parse_note"`
	Media       *messaging.MediaRef   `json:"media"`
	ReplyTo     string                `json:"reply_to"`
}

// WhatsAppIngestor stores verified events and messages. Automated agent
// execution is intentionally not scheduled until an agent runtime is configured.
type WhatsAppIngestor struct {
	db       *db.DB
	repo     repository
	clock    clock.Clock
	delivery DeliveryStatus
	ingest   Ingest
}

func NewWhatsAppIngestor(database *db.DB, clk clock.Clock, ingest Ingest, deliveryService DeliveryStatus) (*WhatsAppIngestor, error) {
	if database == nil || clk == nil || ingest == nil || deliveryService == nil {
		return nil, errors.New("inbox: WhatsApp ingestor requires a database and clock")
	}
	return &WhatsAppIngestor{db: database, repo: repository{database: database}, clock: clk, delivery: deliveryService, ingest: ingest}, nil
}

// ProcessWebhookBatch consumes a batch only after the HTTP boundary has
// authenticated and decoded it. Individual events commit independently because
// one provider delivery may contain events for multiple organizations.
func (i *WhatsAppIngestor) ProcessWebhookBatch(ctx context.Context, batch messaging.WebhookBatch) error {
	for _, event := range batch.Events {
		if err := i.processEvent(ctx, event); err != nil {
			return fmt.Errorf("inbox: process WhatsApp event %q: %w", event.DeliveryID, err)
		}
	}
	return nil
}

type whatsappAccount struct {
	id      string
	orgID   string
	address string
	status  string
}

func (i *WhatsAppIngestor) processEvent(ctx context.Context, event messaging.WebhookEvent) error {
	key := strings.TrimSpace(event.AccountKey)
	if key == "" || strings.TrimSpace(event.DeliveryID) == "" {
		return errors.New("event has no account key or delivery id")
	}
	tx, err := i.db.Pool().Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin inbox transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()

	account, err := i.repo.resolveWhatsAppAccount(ctx, tx, key)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("no WhatsApp channel account is configured for provider account %q", key)
		}
		return fmt.Errorf("resolve WhatsApp channel account: %w", err)
	}

	payload := event.Payload
	if len(payload) == 0 || !json.Valid(payload) {
		payload = json.RawMessage(`{}`)
	}
	eventID, process, err := i.repo.startProviderEvent(ctx, tx, account, event, string(payload))
	if err != nil {
		return fmt.Errorf("record provider event: %w", err)
	}
	if !process {
		return tx.Commit(ctx)
	}

	switch {
	case event.Message != nil:
		if account.status == "active" {
			if err := i.storeInbound(ctx, tx, account, *event.Message); err != nil {
				return err
			}
		}
		status := "processed"
		if account.status != "active" {
			status = "ignored"
		}
		err = i.repo.setProviderEventStatus(ctx, tx, eventID, status, "")
	case event.Status != nil:
		matched, updateErr := i.delivery.UpdateStatus(ctx, tx, account.id, *event.Status)
		if updateErr != nil {
			return updateErr
		}
		status, detail := "processed", ""
		if !matched {
			status, detail = "received", deliveryPendingError
		}
		err = i.repo.setProviderEventStatus(ctx, tx, eventID, status, detail)
		// Unmatched statuses stay pending for reconciliation. Their raw payload is
		// durable even if the send row arrives later.
	default:
		err = i.repo.setProviderEventStatus(ctx, tx, eventID, "ignored", "")
	}
	if err != nil {
		return fmt.Errorf("finish provider event: %w", err)
	}
	return tx.Commit(ctx)
}

func (i *WhatsAppIngestor) storeInbound(ctx context.Context, tx pgx.Tx, account whatsappAccount, in messaging.InboundMessage) error {
	threadID := strings.TrimSpace(in.ConversationID)
	if threadID == "" && strings.TrimSpace(in.From.ProviderID) != "" {
		threadID = "wa_id:" + strings.TrimSpace(in.From.ProviderID)
	}
	if threadID == "" || strings.TrimSpace(in.ProviderMessageID) == "" {
		return errors.New("inbound WhatsApp message has no conversation or provider message id")
	}
	messageAt := in.Timestamp.UTC()
	if messageAt.IsZero() {
		messageAt = i.clock.Now().UTC()
	}
	headers, err := json.Marshal(whatsappMessageHeaders{MessageKind: in.Kind, ParseNote: in.ParseNote, Media: in.Media, ReplyTo: in.ReplyToProviderMessageID})
	if err != nil {
		return fmt.Errorf("encode WhatsApp message metadata: %w", err)
	}
	var contact *conversations.ContactIdentifier
	if in.From.Address != "" || in.From.ProviderID != "" {
		raw := in.From.Address
		if raw == "" {
			raw = in.From.ProviderID
		}
		number := messaging.NormalizeNumberIdentity(raw)
		if number != "" {
			contact = &conversations.ContactIdentifier{Kind: "phone", Value: number, Raw: raw, Channel: "whatsapp", DisplayName: strings.TrimSpace(in.From.DisplayName), ProviderVerified: true}
		}
	}
	_, err = i.ingest.Ingest(ctx, tx, conversations.IngestInput{OrganizationID: account.orgID, AccountID: account.id, Channel: "whatsapp", ProviderMessageID: in.ProviderMessageID, ProviderThreadID: threadID, Contact: contact, FromAddress: in.From.Address, FromName: in.From.DisplayName, To: []string{account.address}, Body: in.Text, Headers: headers, ReceivedAt: messageAt})
	if err != nil {
		return err
	}
	return nil
}
