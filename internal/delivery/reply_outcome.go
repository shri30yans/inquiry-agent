package delivery

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

func (c *ReplyCoordinator) Finish(ctx context.Context, orgID, conversationID, messageID, providerMessageID, state, detail string) error {
	return c.tx.Tx(context.WithoutCancel(ctx), func(ctx context.Context, tx db.Querier) error {
		return c.finishLocked(ctx, tx, orgID, conversationID, messageID, providerMessageID, state, detail)
	})
}

func (c *ReplyCoordinator) FinishManual(ctx context.Context, orgID, conversationID, actorUserID, messageID, providerMessageID, state, detail string) error {
	return c.tx.Tx(context.WithoutCancel(ctx), func(ctx context.Context, tx db.Querier) error {
		if err := c.finishLocked(ctx, tx, orgID, conversationID, messageID, providerMessageID, state, detail); err != nil {
			return err
		}
		if state == "submitted" || state == "accepted_by_provider" || state == "delivered" || state == "read" {
			return recordTeammateReply(ctx, tx, orgID, conversationID, actorUserID, messageID)
		}
		return nil
	})
}

func recordTeammateReply(ctx context.Context, tx db.Querier, orgID, conversationID, actorUserID, messageID string) error {
	return (outcomeRepository{}).recordTeammateReply(ctx, tx, orgID, conversationID, actorUserID, messageID)
}

func (c *ReplyCoordinator) Reconcile(ctx context.Context, orgID, messageID, actorID, status, reason string) error {
	return c.tx.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		current, err := (outcomeRepository{}).reconciliationStatus(ctx, tx, orgID, messageID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrMessageNotFound
		}
		if err != nil {
			return err
		}
		if current != "unknown" {
			return ErrReconciliationResolved
		}
		if err = (outcomeRepository{}).resolveMessage(ctx, tx, orgID, messageID, status); err != nil {
			return err
		}
		return (outcomeRepository{}).recordReconciliation(ctx, tx, orgID, messageID, actorID, status, reason)
	})
}

// finishLocked finalizes a reply in the caller's transaction. The caller must
// use the same conversation-then-draft lock order as reserve and reject.
func (c *ReplyCoordinator) finishLocked(ctx context.Context, tx db.Querier, orgID, conversationID, messageID, providerMessageID, state, detail string) error {
	if state != "accepted_by_provider" && state != "submitted" && state != "unknown" {
		state = "failed"
	}
	if err := (outcomeRepository{}).lockConversation(ctx, tx, conversationID, orgID); err != nil {
		return fmt.Errorf("lock reply conversation before finalizing: %w", err)
	}
	record, err := (outcomeRepository{}).replyOutcome(ctx, tx, messageID, orgID, conversationID)
	if err != nil {
		return fmt.Errorf("read reply reservation before finalizing: %w", err)
	}
	draftID, sourceMessageID, internetMessageID, channel := record.DraftID, record.SourceMessageID, record.InternetMessageID, record.Channel
	draftAutoState := ""
	if draftID != "" {
		if draftAutoState, err = (outcomeRepository{}).lockDraftState(ctx, tx, draftID, orgID, conversationID); err != nil {
			return fmt.Errorf("lock reply draft before finalizing: %w", err)
		}
	}
	if providerMessageID == "" && internetMessageID != "" {
		providerMessageID = internetMessageID
	}
	changed, err := (outcomeRepository{}).finishMessage(ctx, tx, messageID, orgID, providerMessageID, state, detail, conversationID)
	if err != nil {
		return fmt.Errorf("record reply outcome: %w", err)
	}
	if changed != 1 {
		// Another finalizer or the stalled-send reconciler already advanced
		// this reservation. The message and draft transition together, so a
		// repeated finish must not reapply conversation counters.
		return nil
	}
	if state == "failed" {
		if draftID != "" {
			var draftResult int64
			if draftAutoState == "sending" {
				draftResult, err = (outcomeRepository{}).restoreAutomaticDraft(ctx, tx, draftID, detail)
			} else {
				draftResult, err = (outcomeRepository{}).restoreManualDraft(ctx, tx, draftID, detail, messageID)
			}
			if err != nil {
				return fmt.Errorf("restore failed reply draft for review: %w", err)
			}
			if draftResult != 1 {
				return errors.New("inbox: reserved draft changed before failed delivery was recorded")
			}
		}
		if err := (outcomeRepository{}).releaseAttachments(ctx, tx, messageID); err != nil {
			return fmt.Errorf("release failed reply attachments: %w", err)
		}
		return nil
	}
	if draftID != "" {
		var draftResult int64
		switch state {
		case "unknown":
			if draftAutoState == "sending" {
				draftResult, err = (outcomeRepository{}).markUnknownAutomatic(ctx, tx, draftID, messageID)
			} else {
				draftResult, err = (outcomeRepository{}).markUnknownManual(ctx, tx, draftID, messageID)
			}
		case "accepted_by_provider", "submitted":
			if draftAutoState == "sending" {
				draftResult, err = (outcomeRepository{}).markSentAutomatic(ctx, tx, draftID, messageID)
			} else {
				draftResult, err = (outcomeRepository{}).markSentManual(ctx, tx, draftID, messageID)
			}
		}
		if err != nil {
			return fmt.Errorf("finalize reply draft: %w", err)
		}
		if draftResult != 1 {
			return errors.New("inbox: reserved draft changed before delivery was recorded")
		}
	}
	clearUnread := false
	if state != "unknown" && sourceMessageID != "" {
		var latestInboundID string
		latestInboundID, err = (outcomeRepository{}).latestInbound(ctx, tx, conversationID, orgID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		clearUnread = latestInboundID == sourceMessageID
	}
	if err = (outcomeRepository{}).incrementConversation(ctx, tx, conversationID, orgID, clearUnread); err != nil {
		return err
	}
	if state != "unknown" && sourceMessageID != "" {
		if clearUnread {
			if err = (outcomeRepository{}).setWaitingCustomer(ctx, tx, conversationID, orgID); err != nil {
				return err
			}
		}
	}
	if state == "submitted" && channel == "website" && c.website != nil {
		if err := c.website.WebsiteReplyPublished(ctx, tx, orgID, conversationID, messageID); err != nil {
			return fmt.Errorf("delivery: enqueue opted-in website reply: %w", err)
		}
	}
	return nil
}

// MarshalEnvelopeMetadata returns compact JSON suitable for deterministic
// payload hashing and private persistence alongside the RFC headers.
