package delivery

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/zyphrlabs/inquiry-agent/internal/handling"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

var (
	ErrMessageNotFound        = errors.New("delivery: outbound message not found")
	ErrReconciliationResolved = errors.New("delivery: message delivery is not awaiting reconciliation")
)

type WhatsAppTemplate struct {
	ID, AccountID, AccountName, AccountAddress, Label, ProviderTemplateName, Language string
	BodyParameterCount                                                                int
}

func (c *ReplyCoordinator) ResolveWhatsAppTemplate(ctx context.Context, orgID, accountID, templateID string) (WhatsAppTemplate, bool, error) {
	t, err := (replyRepository{}).whatsappTemplate(ctx, c.q, orgID, accountID, templateID)
	if errors.Is(err, pgx.ErrNoRows) {
		return WhatsAppTemplate{}, false, nil
	}
	return t, err == nil, err
}

func (c *ReplyCoordinator) EmailOutboxConnected(ctx context.Context, orgID, accountID string) (bool, error) {
	status, err := (replyRepository{}).outboxStatus(ctx, c.q, accountID, orgID)
	return status == "connected", err
}

// ErrInvalidAttachmentSelection marks an attachment that is missing, expired or already linked.
var ErrInvalidAttachmentSelection = errors.New("inbox: one or more attachments are invalid or expired")

// ReplyTransactions keeps reservation and finalization changes atomic.
type ReplyTransactions interface {
	Tx(ctx context.Context, fn func(ctx context.Context, tx db.Querier) error) error
}

type WebsiteReplyPublisher interface {
	WebsiteReplyPublished(context.Context, db.Querier, string, string, string) error
}

// ReplyCoordinator owns the shared manual and automatic send state machine.
// Provider calls always happen after a reservation transaction commits.
type ReplyCoordinator struct {
	q       db.Querier
	tx      ReplyTransactions
	website WebsiteReplyPublisher
}

func (c *ReplyCoordinator) SetWebsiteReplyPublisher(publisher WebsiteReplyPublisher) {
	c.website = publisher
}

func (c *ReplyCoordinator) LockReplyContext(ctx context.Context, tx db.Querier, orgID, conversationID, draftID string) (handling.ReplyContext, error) {
	locked, err := c.lockReplyContext(ctx, tx, orgID, conversationID, draftID)
	if err != nil {
		return handling.ReplyContext{}, err
	}
	out := handling.ReplyContext{LatestInboundID: locked.latestInboundID}
	if locked.draft != nil {
		out.Draft = &handling.ReplyDraft{Status: locked.draft.status, AutoState: locked.draft.autoState, Channel: locked.draft.channel, SourceMessageID: locked.draft.sourceMessageID, Body: locked.draft.body, AutoRequestID: locked.draft.autoRequestID, Source: locked.draft.source}
	}
	return out, nil
}

func (c *ReplyCoordinator) ReserveAutomaticLocked(ctx context.Context, tx db.Querier, in ReplyReservation) (string, bool, error) {
	return c.reserveLocked(ctx, tx, in, true)
}

func (c *ReplyCoordinator) FinishLocked(ctx context.Context, tx db.Querier, orgID, conversationID, messageID, providerMessageID, state, detail string) error {
	return c.finishLocked(ctx, tx, orgID, conversationID, messageID, providerMessageID, state, detail)
}

// NewReplyCoordinator constructs the reply persistence coordinator.
func NewReplyCoordinator(q db.Querier, tx ReplyTransactions) (*ReplyCoordinator, error) {
	if q == nil || tx == nil {
		return nil, errors.New("inbox: reply coordinator needs a querier and transaction runner")
	}
	return &ReplyCoordinator{q: q, tx: tx}, nil
}

// ReplyTarget contains the active sending account and latest inbound metadata.
type ReplyTarget struct {
	AccountID, Channel, Provider, Address   string
	DisplayName, AccountReplyTo, AccountBCC string
	ConversationSubject, ThreadID           string
	Contact, ContactName                    string
	ReplyTo, ListID, SourceMessageID        string
	ProviderMessageID, InternetMessageID    *string
	LastInboundAt                           *time.Time
	References                              []string
	Settings                                []byte
}

// Target returns the active sending account and the latest inbound message.
// RFC Reply-To takes precedence over From for the recipient.
func (c *ReplyCoordinator) Target(ctx context.Context, orgID, conversationID string) (ReplyTarget, error) {
	return (replyRepository{}).target(ctx, c.q, orgID, conversationID)
}

// DraftAvailable remains as a read-only convenience for callers; reservation
// revalidates availability while holding the conversation and draft locks.
func (c *ReplyCoordinator) DraftAvailable(ctx context.Context, orgID, conversationID, draftID string) (bool, error) {
	return (replyRepository{}).draftAvailable(ctx, c.q, orgID, conversationID, draftID)
}

// ReplyReservation contains the immutable outbound intent to persist before
// calling an email or messaging provider.
type ReplyReservation struct {
	OrganizationID, ConversationID, AccountID string
	Channel, Subject, Body, TemplateName      string
	AIGenerated                               bool
	ClientRequestID                           string
	DraftID, ReviewerID, SourceMessageID      string
	InternetMessageID                         string
	AttachmentIDs                             []string
	Envelope                                  ReplyEnvelope
}

// RecordedReply identifies a previously reserved reply.
type RecordedReply struct {
	ConversationID string
	State          string
}

// Find returns a reply previously submitted with the same client request id.
func (c *ReplyCoordinator) Find(ctx context.Context, orgID, clientRequestID string) (RecordedReply, bool, error) {
	reply, err := (replyRepository{}).findMessage(ctx, c.q, orgID, clientRequestID)
	if errors.Is(err, pgx.ErrNoRows) {
		return RecordedReply{}, false, nil
	}
	return reply, err == nil, err
}

// Reserve creates the outbound message and claims an optional human-reviewed
// draft atomically. Replays are accepted only when their complete send intent
// matches the original payload hash.
func (c *ReplyCoordinator) Reserve(ctx context.Context, in ReplyReservation) (messageID string, created bool, err error) {
	err = c.tx.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		var reserveErr error
		messageID, created, reserveErr = c.reserveLocked(ctx, tx, in, false)
		return reserveErr
	})
	return messageID, created, err
}

// PublishWebsite reserves and publishes a website reply in one transaction.
// A submitted website message means it is available to poll from the server;
// it does not assert that a browser has read it.
func (c *ReplyCoordinator) PublishWebsite(ctx context.Context, in ReplyReservation) (RecordedReply, error) {
	if in.Channel != "website" {
		return RecordedReply{}, errors.New("inbox: local publication requires a website reply")
	}
	var result RecordedReply
	err := c.tx.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		messageID, created, err := c.reserveLocked(ctx, tx, in, false)
		if err != nil {
			return err
		}
		if !created {
			reply, err := (replyRepository{}).messageState(ctx, tx, messageID, in.OrganizationID, in.ConversationID)
			if err != nil {
				return err
			}
			result = RecordedReply{ConversationID: in.ConversationID, State: reply}
			return nil
		}
		if err := c.finishLocked(ctx, tx, in.OrganizationID, in.ConversationID, messageID, "", "submitted", ""); err != nil {
			return err
		}
		if in.ReviewerID != "" {
			if err := recordTeammateReply(ctx, tx, in.OrganizationID, in.ConversationID, in.ReviewerID, messageID); err != nil {
				return err
			}
		}
		result = RecordedReply{ConversationID: in.ConversationID, State: "submitted"}
		return nil
	})
	return result, err
}

// LinkAttachments is kept for reconciliation tools that link files after a
// separately persisted provider receipt; normal reply reservation links them
// before the provider call.
func (c *ReplyCoordinator) LinkAttachments(ctx context.Context, orgID, conversationID, messageID string, attachmentIDs []string) error {
	if len(attachmentIDs) == 0 {
		return nil
	}
	return c.tx.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		rows, err := (replyRepository{}).linkReservedAttachments(ctx, tx, attachmentIDs, orgID, conversationID, messageID, true)
		if err != nil {
			return err
		}
		if rows != int64(len(attachmentIDs)) {
			return ErrInvalidAttachmentSelection
		}
		return nil
	})
}

// RejectDraft atomically rejects an awaiting draft and cancels any queued
// automatic send. An in-flight reservation cannot be rejected.
func (c *ReplyCoordinator) RejectDraft(ctx context.Context, orgID, draftID, reviewerID, reason string) (bool, error) {
	changed := false
	err := c.tx.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		conversationID, lookupErr := (replyRepository{}).draftConversation(ctx, tx, draftID, orgID)
		if err := lookupErr; err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			return err
		}
		locked, err := c.lockReplyContext(ctx, tx, orgID, conversationID, draftID)
		if err != nil {
			if errors.Is(err, ErrDraftUnavailable) {
				return nil
			}
			return err
		}
		if locked.draft == nil || (locked.draft.status != "proposed" && locked.draft.status != "edited") || locked.draft.autoState == "sending" {
			return nil
		}
		autoState := locked.draft.autoState
		if autoState == "queued" {
			autoState = "skipped"
		}
		rows, err := (replyRepository{}).rejectDraft(ctx, tx, draftID, orgID, autoState, reason, reviewerID)
		if err != nil {
			return err
		}
		changed = rows == 1
		return nil
	})
	return changed, err
}

// Finish records provider outcome and finalizes the linked draft in one
// transaction. It uses the same conversation-then-draft lock order as reserve,
// reject, and inbound ingestion.
func MarshalEnvelopeMetadata(value any) json.RawMessage {
	encoded, err := json.Marshal(value)
	if err != nil {
		return nil
	}
	return encoded
}
