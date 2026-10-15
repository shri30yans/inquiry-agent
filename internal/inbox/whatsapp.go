// Package inbox owns the application boundary between provider events and the
// tenant-scoped conversation store.
package inbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/zyphrlabs/inquiry-agent/internal/integrations/messaging"
	"github.com/zyphrlabs/inquiry-agent/internal/integrations/messaging/whatsappcloud"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/clock"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

const whatsappProvider = "whatsapp_cloud"

type whatsappMessageHeaders struct {
	MessageKind messaging.MessageKind `json:"message_kind"`
	ParseNote   string                `json:"parse_note"`
	Media       *messaging.MediaRef   `json:"media"`
	ReplyTo     string                `json:"reply_to"`
}

// WhatsAppIngestor stores verified events and messages. Automated agent
// execution is intentionally not scheduled until an agent runtime is configured.
type WhatsAppIngestor struct {
	db           *db.DB
	clock        clock.Clock
	statusParser *whatsappcloud.Adapter
}

func NewWhatsAppIngestor(database *db.DB, clk clock.Clock) (*WhatsAppIngestor, error) {
	if database == nil || clk == nil {
		return nil, errors.New("inbox: WhatsApp ingestor requires a database and clock")
	}
	return &WhatsAppIngestor{db: database, clock: clk, statusParser: whatsappcloud.New(messaging.Deps{Clock: clk})}, nil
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

	var account whatsappAccount
	err = tx.QueryRow(ctx, `
		SELECT id::text, org_id::text, from_address::text, status
		FROM channel_accounts
		WHERE channel = 'whatsapp' AND provider = $1 AND settings->>'phone_number_id' = $2
		FOR SHARE`,
		whatsappProvider, key,
	).Scan(&account.id, &account.orgID, &account.address, &account.status)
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
	var eventID string
	err = tx.QueryRow(ctx, `
		INSERT INTO provider_events
		    (org_id, account_id, provider, delivery_id, event_type, payload, signature_verified, status, attempts)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6::jsonb, true, 'processing', 1)
		ON CONFLICT (org_id, provider, delivery_id) DO NOTHING
		RETURNING id::text`,
		account.orgID, account.id, whatsappProvider, event.DeliveryID, event.Type, string(payload),
	).Scan(&eventID)
	if errors.Is(err, pgx.ErrNoRows) {
		var existingStatus string
		err = tx.QueryRow(ctx, `
			SELECT id::text, status FROM provider_events
			WHERE org_id = $1::uuid AND provider = $2 AND delivery_id = $3
			FOR UPDATE`, account.orgID, whatsappProvider, event.DeliveryID).Scan(&eventID, &existingStatus)
		if err != nil {
			return fmt.Errorf("load duplicate provider event: %w", err)
		}
		if existingStatus != "received" {
			return tx.Commit(ctx)
		}
		if _, err := tx.Exec(ctx, `
			UPDATE provider_events SET status = 'processing', attempts = attempts + 1, last_error = NULL
			WHERE id = $1::uuid`, eventID); err != nil {
			return fmt.Errorf("reopen provider event: %w", err)
		}
	}
	if err != nil {
		return fmt.Errorf("record provider event: %w", err)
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
		_, err = tx.Exec(ctx, `UPDATE provider_events SET status = $2, processed_at = now() WHERE id = $1::uuid`, eventID, status)
	case event.Status != nil:
		matched, updateErr := i.updateDelivery(ctx, tx, account, *event.Status)
		if updateErr != nil {
			return updateErr
		}
		if matched {
			_, err = tx.Exec(ctx, `UPDATE provider_events SET status = 'processed', processed_at = now() WHERE id = $1::uuid`, eventID)
		} else {
			_, err = tx.Exec(ctx, `UPDATE provider_events SET status = 'received', last_error = 'waiting for outbound message row' WHERE id = $1::uuid`, eventID)
		}
		// Unmatched statuses stay pending for reconciliation. Their raw payload is
		// durable even if the send row arrives later.
	default:
		_, err = tx.Exec(ctx, `UPDATE provider_events SET status = 'ignored', processed_at = now() WHERE id = $1::uuid`, eventID)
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

	var conversationID string
	err := tx.QueryRow(ctx, `
		INSERT INTO conversations
		    (org_id, account_id, channel, provider_thread_id, status, last_message_at, first_inbound_at)
		VALUES ($1::uuid, $2::uuid, 'whatsapp', $3, 'open', $4, $4)
		ON CONFLICT (account_id, provider_thread_id)
		DO UPDATE SET updated_at = now()
		RETURNING id::text`, account.orgID, account.id, threadID, messageAt).Scan(&conversationID)
	if err != nil {
		return fmt.Errorf("upsert conversation: %w", err)
	}

	headerData, err := json.Marshal(whatsappMessageHeaders{
		MessageKind: in.Kind,
		ParseNote:   in.ParseNote,
		Media:       in.Media,
		ReplyTo:     in.ReplyToProviderMessageID,
	})
	if err != nil {
		return fmt.Errorf("encode WhatsApp message metadata: %w", err)
	}
	var messageID string
	err = tx.QueryRow(ctx, `
		INSERT INTO messages
		    (org_id, conversation_id, account_id, direction, channel, provider_message_id,
		     headers, from_addr, from_name, to_addrs, body_text, sent_at)
		VALUES ($1::uuid, $2::uuid, $3::uuid, 'inbound', 'whatsapp', $4,
		        $5::jsonb, NULLIF($6, '')::citext, $7, ARRAY[$8]::citext[], $9, $10)
		ON CONFLICT (account_id, provider_message_id) DO NOTHING
		RETURNING id::text`,
		account.orgID, conversationID, account.id, in.ProviderMessageID, string(headerData),
		in.From.Address, in.From.DisplayName, account.address, in.Text, messageAt,
	).Scan(&messageID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("insert inbound message: %w", err)
	}
	if err := reopenConversationForInbound(ctx, tx, account.orgID, conversationID); err != nil {
		return err
	}

	if _, err := tx.Exec(ctx, `
		UPDATE conversations
		SET message_count = message_count + 1,
		    unread_count = unread_count + 1,
		    last_message_at = GREATEST(COALESCE(last_message_at, $2), $2),
		    first_inbound_at = LEAST(COALESCE(first_inbound_at, $2), $2)
		WHERE id = $1::uuid`, conversationID, messageAt); err != nil {
		return fmt.Errorf("update conversation counters: %w", err)
	}
	if sender, ok := whatsappSender(in.From); ok {
		if err := linkConversationContact(ctx, tx, account.orgID, conversationID, sender); err != nil {
			return err
		}
	}
	return applyEscalationRules(ctx, tx, account.orgID, conversationID, messageID, in.Text)
}

func (i *WhatsAppIngestor) updateDelivery(ctx context.Context, tx pgx.Tx, account whatsappAccount, status messaging.StatusUpdate) (bool, error) {
	delivery := status.Status.DeliveryStatusColumn()
	checkedAt := pgtype.Timestamptz{}
	var messageID, current string
	var reconcileRequired bool
	err := tx.QueryRow(ctx, `
		SELECT id::text, delivery_status, delivery_checked_at, reconcile_required
		FROM messages
		WHERE account_id = $1::uuid AND provider_message_id = $2 AND direction = 'outbound'
		FOR UPDATE`, account.id, status.ProviderMessageID,
	).Scan(&messageID, &current, &checkedAt, &reconcileRequired)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("load message delivery before update: %w", err)
	}

	at := status.Timestamp.UTC()
	if status.Timestamp.IsZero() {
		at = i.clock.Now().UTC()
	}
	priorCheckedAt := deliveryTimestamp(checkedAt)
	next, apply := providerDeliveryTransition(current, delivery, at, priorCheckedAt, reconcileRequired)
	if delivery == "" {
		// Unknown provider words are retained as descriptive event metadata, but
		// they must not replace a known delivery state or clear reconciliation.
		apply = priorCheckedAt == nil || !at.Before(*priorCheckedAt)
		next = current
	}
	if !apply {
		return true, nil
	}

	code := ""
	if status.ProviderErrorCode != 0 {
		code = strconv.Itoa(status.ProviderErrorCode)
	}
	if delivery == "" {
		_, err = tx.Exec(ctx, `
			UPDATE messages
			SET delivery_detail = COALESCE(NULLIF($2, ''), delivery_detail),
			    provider_error_code = COALESCE(NULLIF($3, ''), provider_error_code),
			    delivery_checked_at = GREATEST(COALESCE(delivery_checked_at, $4), $4)
			WHERE id = $1::uuid`, messageID, status.Detail, code, at)
	} else {
		_, err = tx.Exec(ctx, `
			UPDATE messages
			SET delivery_status = $2,
			    delivery_detail = NULLIF($3, ''),
			    provider_error_code = NULLIF($4, ''),
			    delivery_checked_at = GREATEST(COALESCE(delivery_checked_at, $5), $5),
			    reconcile_required = false
			WHERE id = $1::uuid`, messageID, next, status.Detail, code, at)
	}
	if err != nil {
		return false, fmt.Errorf("update message delivery: %w", err)
	}
	return true, nil
}
