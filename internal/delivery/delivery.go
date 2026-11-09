package delivery

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/zyphrlabs/inquiry-agent/internal/integrations/messaging"
	"github.com/zyphrlabs/inquiry-agent/internal/integrations/messaging/whatsappcloud"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/clock"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

const (
	PendingDeliveryEventError = "waiting for outbound message row"
	defaultReplayLimit        = 100
	maxReplayLimit            = 500
)

// WhatsAppStatusService applies provider delivery outcomes and replays durable
// status events that arrived before their outbound message row.
type WhatsAppStatusService struct {
	db           *db.DB
	clock        clock.Clock
	statusParser *whatsappcloud.Adapter
}

func NewWhatsAppStatusService(database *db.DB, clk clock.Clock) (*WhatsAppStatusService, error) {
	if database == nil || clk == nil {
		return nil, errors.New("delivery: WhatsApp status service requires database and clock")
	}
	return &WhatsAppStatusService{db: database, clock: clk, statusParser: whatsappcloud.New(messaging.Deps{Clock: clk})}, nil
}

// UpdateStatus applies one verified WhatsApp status inside the provider-event transaction.
func (s *WhatsAppStatusService) UpdateStatus(ctx context.Context, tx db.Querier, accountID string, status messaging.StatusUpdate) (bool, error) {
	deliveryStatus := status.Status.DeliveryStatusColumn()
	message, err := (providerRepository{}).lockMessage(ctx, tx, accountID, status.ProviderMessageID)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("load message delivery before update: %w", err)
	}

	at := status.Timestamp.UTC()
	if status.Timestamp.IsZero() {
		at = s.clock.Now().UTC()
	}
	priorCheckedAt := message.CheckedAt
	next, apply := providerDeliveryTransition(message.Status, deliveryStatus, at, priorCheckedAt, message.ReconcileRequired)
	if deliveryStatus == "" {
		apply = priorCheckedAt == nil || !at.Before(*priorCheckedAt)
		next = message.Status
	}
	if !apply {
		return true, nil
	}

	code := ""
	if status.ProviderErrorCode != 0 {
		code = strconv.Itoa(status.ProviderErrorCode)
	}
	err = (providerRepository{}).updateStatus(ctx, tx, message.ID, next, status.Detail, code, at, deliveryStatus != "")
	if err != nil {
		return false, fmt.Errorf("update message delivery: %w", err)
	}
	return true, nil
}

// ReplayPendingStatuses retries WhatsApp status events kept before their send row was persisted.
func (s *WhatsAppStatusService) ReplayPendingStatuses(ctx context.Context, limit int) (int, error) {
	if limit < 1 {
		limit = defaultReplayLimit
	}
	if limit > maxReplayLimit {
		limit = maxReplayLimit
	}
	tx, err := s.db.Pool().Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("begin WhatsApp provider-event replay: %w", err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	events, err := (providerRepository{}).pendingEvents(ctx, tx, PendingDeliveryEventError, limit)
	if err != nil {
		return 0, fmt.Errorf("select pending WhatsApp statuses: %w", err)
	}
	for _, event := range events {
		status, decodeErr := s.statusParser.DecodeStatusPayload(json.RawMessage(event.Payload))
		if decodeErr != nil {
			if err := (providerRepository{}).failEvent(ctx, tx, event.ID, decodeErr.Error()); err != nil {
				return 0, fmt.Errorf("mark invalid WhatsApp status event failed: %w", err)
			}
			continue
		}
		matched, err := s.UpdateStatus(ctx, tx, event.AccountID, status)
		if err != nil {
			return 0, err
		}
		err = (providerRepository{}).finishEvent(ctx, tx, event.ID, matched)
		if err != nil {
			return 0, fmt.Errorf("finish replayed WhatsApp status event: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("commit WhatsApp provider-event replay: %w", err)
	}
	return len(events), nil
}

// providerDeliveryTransition merges provider evidence without allowing stale failures to erase stronger outcomes.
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
