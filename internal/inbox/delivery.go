package inbox

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

const (
	pendingDeliveryEventError = "waiting for outbound message row"
	defaultReplayLimit        = 100
	maxReplayLimit            = 500
)

// ReplayPendingStatuses retries WhatsApp status events that arrived before the
// send finalizer stored their provider message id. Each event remains in
// provider_events with its original payload until correlation succeeds.
func (i *WhatsAppIngestor) ReplayPendingStatuses(ctx context.Context, limit int) (int, error) {
	if limit < 1 {
		limit = defaultReplayLimit
	}
	if limit > maxReplayLimit {
		limit = maxReplayLimit
	}
	tx, err := i.db.Pool().Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("begin WhatsApp provider-event replay: %w", err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()

	rows, err := tx.Query(ctx, `
		SELECT id::text, org_id::text, account_id::text, payload::text
		FROM provider_events
		WHERE provider='whatsapp_cloud' AND event_type='message.status'
		  AND signature_verified=true AND status='received' AND last_error=$1 AND account_id IS NOT NULL
		  AND updated_at <= now() - make_interval(secs =>
		      LEAST(900::double precision, power(2::double precision, LEAST(attempts, 10))))
		ORDER BY updated_at, received_at, id
		FOR UPDATE SKIP LOCKED
		LIMIT $2`, pendingDeliveryEventError, limit)
	if err != nil {
		return 0, fmt.Errorf("select pending WhatsApp statuses: %w", err)
	}
	type pendingEvent struct {
		id, orgID, accountID string
		payload              []byte
	}
	events := make([]pendingEvent, 0, limit)
	for rows.Next() {
		var event pendingEvent
		if err := rows.Scan(&event.id, &event.orgID, &event.accountID, &event.payload); err != nil {
			rows.Close()
			return 0, fmt.Errorf("read pending WhatsApp status: %w", err)
		}
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, fmt.Errorf("read pending WhatsApp statuses: %w", err)
	}
	rows.Close()

	for _, event := range events {
		status, decodeErr := i.statusParser.DecodeStatusPayload(json.RawMessage(event.payload))
		if decodeErr != nil {
			if _, err := tx.Exec(ctx, `
				UPDATE provider_events
				SET status='failed', attempts=attempts+1, last_error=$2
				WHERE id=$1::uuid`, event.id, decodeErr.Error()); err != nil {
				return 0, fmt.Errorf("mark invalid WhatsApp status event failed: %w", err)
			}
			continue
		}

		account := whatsappAccount{id: event.accountID, orgID: event.orgID}
		matched, err := i.updateDelivery(ctx, tx, account, status)
		if err != nil {
			return 0, err
		}
		if matched {
			_, err = tx.Exec(ctx, `
				UPDATE provider_events
				SET status='processed', attempts=attempts+1, last_error=NULL, processed_at=now()
				WHERE id=$1::uuid`, event.id)
		} else {
			_, err = tx.Exec(ctx, `
				UPDATE provider_events
				SET status='received', attempts=attempts+1, last_error=$2
				WHERE id=$1::uuid`, event.id, pendingDeliveryEventError)
		}
		if err != nil {
			return 0, fmt.Errorf("finish replayed WhatsApp status event: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("commit WhatsApp provider-event replay: %w", err)
	}
	return len(events), nil
}

// providerDeliveryTransition merges one provider answer into the current
// delivery state. A timestamp orders conflicting statuses of equal strength;
// delivered and read are stronger evidence than a failure even when provider
// clocks report an older timestamp.
func providerDeliveryTransition(current, incoming string, eventAt time.Time, checkedAt *time.Time, reconcileRequired bool) (string, bool) {
	if incoming == "" {
		return current, false
	}
	stale := checkedAt != nil && eventAt.Before(*checkedAt)
	switch incoming {
	case "read":
		if current == "read" {
			return current, !stale
		}
		return "read", true
	case "delivered":
		if current == "read" {
			return current, false
		}
		if current == "delivered" {
			return current, !stale
		}
		return "delivered", true
	case "accepted_by_provider":
		if current == "delivered" || current == "read" || current == "bounced" {
			return current, false
		}
		if current == "failed" && checkedAt != nil && !eventAt.After(*checkedAt) && !reconcileRequired {
			return current, false
		}
		if stale && !reconcileRequired {
			return current, false
		}
		if current == incoming {
			return current, !stale
		}
		return incoming, true
	case "failed":
		if current == "delivered" || current == "read" || current == "bounced" {
			return current, false
		}
		if stale && !reconcileRequired {
			return current, false
		}
		if current == "failed" {
			return current, !stale
		}
		return "failed", true
	default:
		return current, false
	}
}

func deliveryTimestamp(value pgtype.Timestamptz) *time.Time {
	if !value.Valid {
		return nil
	}
	stamp := value.Time.UTC()
	return &stamp
}
