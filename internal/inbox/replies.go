package inbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

// ErrInvalidAttachmentSelection marks an attachment that is missing, expired or already linked.
var ErrInvalidAttachmentSelection = errors.New("inbox: one or more attachments are invalid or expired")

// ReplyTransactions keeps reservation and finalization changes atomic.
type ReplyTransactions interface {
	Tx(ctx context.Context, fn func(ctx context.Context, tx db.Querier) error) error
}

// ReplyCoordinator owns the shared manual and automatic send state machine.
// Provider calls always happen after a reservation transaction commits.
type ReplyCoordinator struct {
	q  db.Querier
	tx ReplyTransactions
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
	var t ReplyTarget
	err := c.q.QueryRow(ctx, `SELECT c.account_id::text,c.channel,a.provider,a.from_address::text,
		COALESCE(a.display_name,''),COALESCE(a.reply_to::text,''),COALESCE(a.bcc_address::text,''),
		c.subject,COALESCE(c.provider_thread_id,''),
		COALESCE(NULLIF(m.headers->>'Reply-To',''),m.from_addr::text,m.to_addrs[1]::text,''),COALESCE(m.from_name,''),
		COALESCE(m.headers->>'List-Id',''),COALESCE(m.id::text,''),m.provider_message_id,m.internet_message_id,
		m.sent_at,m.thread_references,a.settings
		FROM conversations c JOIN channel_accounts a ON a.id=c.account_id
		LEFT JOIN LATERAL(SELECT id,headers,from_addr,to_addrs,from_name,provider_message_id,internet_message_id,sent_at,received_at,thread_references
			FROM messages WHERE conversation_id=c.id AND direction='inbound'
			ORDER BY received_at DESC,created_at DESC,id DESC LIMIT 1)m ON true
		WHERE c.id=$1::uuid AND c.org_id=$2::uuid AND a.status='active'`, conversationID, orgID).
		Scan(&t.AccountID, &t.Channel, &t.Provider, &t.Address, &t.DisplayName, &t.AccountReplyTo,
			&t.AccountBCC, &t.ConversationSubject, &t.ThreadID, &t.Contact, &t.ContactName, &t.ListID,
			&t.SourceMessageID, &t.ProviderMessageID, &t.InternetMessageID, &t.LastInboundAt, &t.References, &t.Settings)
	return t, err
}

// DraftAvailable remains as a read-only convenience for callers; reservation
// revalidates availability while holding the conversation and draft locks.
func (c *ReplyCoordinator) DraftAvailable(ctx context.Context, orgID, conversationID, draftID string) (bool, error) {
	var available bool
	err := c.q.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM drafts WHERE id=$1::uuid AND org_id=$2::uuid AND conversation_id=$3::uuid AND status IN ('proposed','edited') AND auto_reply_state NOT IN ('sending','sent','unknown'))`, draftID, orgID, conversationID).Scan(&available)
	return available, err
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
	var reply RecordedReply
	err := c.q.QueryRow(ctx, `SELECT conversation_id::text,delivery_status FROM messages WHERE org_id=$1::uuid AND client_request_id=$2::uuid`, orgID, clientRequestID).Scan(&reply.ConversationID, &reply.State)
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
			var state string
			if err := tx.QueryRow(ctx, `SELECT delivery_status FROM messages WHERE id=$1::uuid AND org_id=$2::uuid AND conversation_id=$3::uuid`, messageID, in.OrganizationID, in.ConversationID).Scan(&state); err != nil {
				return err
			}
			result = RecordedReply{ConversationID: in.ConversationID, State: state}
			return nil
		}
		if err := c.finishLocked(ctx, tx, in.OrganizationID, in.ConversationID, messageID, "", "submitted", ""); err != nil {
			return err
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
		result, err := tx.Exec(ctx, `UPDATE message_attachments SET message_id=$4::uuid,status='stored',expires_at=NULL WHERE id=ANY($1::uuid[]) AND org_id=$2::uuid AND conversation_id=$3::uuid AND message_id IS NULL AND status='sending' AND expires_at>now()`, attachmentIDs, orgID, conversationID, messageID)
		if err != nil {
			return err
		}
		if result.RowsAffected() != int64(len(attachmentIDs)) {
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
		var conversationID string
		if err := tx.QueryRow(ctx, `SELECT conversation_id::text FROM drafts WHERE id=$1::uuid AND org_id=$2::uuid`, draftID, orgID).Scan(&conversationID); err != nil {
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
		result, err := tx.Exec(ctx, `UPDATE drafts SET status='rejected',auto_reply_state=$3,rejection_reason=$4,reviewed_by=$5::uuid,reviewed_at=now() WHERE id=$1::uuid AND org_id=$2::uuid AND status IN ('proposed','edited') AND auto_reply_state<>'sending'`, draftID, orgID, autoState, reason, reviewerID)
		if err != nil {
			return err
		}
		changed = result.RowsAffected() == 1
		return nil
	})
	return changed, err
}

// Finish records provider outcome and finalizes the linked draft in one
// transaction. It uses the same conversation-then-draft lock order as reserve,
// reject, and inbound ingestion.
func (c *ReplyCoordinator) Finish(ctx context.Context, orgID, conversationID, messageID, providerMessageID, state, detail string) error {
	return c.tx.Tx(context.WithoutCancel(ctx), func(ctx context.Context, tx db.Querier) error {
		return c.finishLocked(ctx, tx, orgID, conversationID, messageID, providerMessageID, state, detail)
	})
}

// finishLocked finalizes a reply in the caller's transaction. The caller must
// use the same conversation-then-draft lock order as reserve and reject.
func (c *ReplyCoordinator) finishLocked(ctx context.Context, tx db.Querier, orgID, conversationID, messageID, providerMessageID, state, detail string) error {
	if state != "accepted_by_provider" && state != "submitted" && state != "unknown" {
		state = "failed"
	}
	if err := tx.QueryRow(ctx, `SELECT id FROM conversations WHERE id=$1::uuid AND org_id=$2::uuid FOR UPDATE`, conversationID, orgID).Scan(new(string)); err != nil {
		return fmt.Errorf("lock reply conversation before finalizing: %w", err)
	}
	var draftID, sourceMessageID, internetMessageID string
	if err := tx.QueryRow(ctx, `SELECT COALESCE(source_draft_id::text,''),COALESCE(source_message_id::text,''),COALESCE(internet_message_id,'') FROM messages WHERE id=$1::uuid AND org_id=$2::uuid AND conversation_id=$3::uuid`, messageID, orgID, conversationID).Scan(&draftID, &sourceMessageID, &internetMessageID); err != nil {
		return fmt.Errorf("read reply reservation before finalizing: %w", err)
	}
	draftAutoState := ""
	if draftID != "" {
		if err := tx.QueryRow(ctx, `SELECT auto_reply_state FROM drafts WHERE id=$1::uuid AND org_id=$2::uuid AND conversation_id=$3::uuid FOR UPDATE`, draftID, orgID, conversationID).Scan(&draftAutoState); err != nil {
			return fmt.Errorf("lock reply draft before finalizing: %w", err)
		}
	}
	if providerMessageID == "" && internetMessageID != "" {
		providerMessageID = internetMessageID
	}
	result, err := tx.Exec(ctx, `UPDATE messages SET provider_message_id=NULLIF($3,''),delivery_status=$4,delivery_detail=NULLIF($5,''),reconcile_required=$6,sent_at=now() WHERE id=$1::uuid AND org_id=$2::uuid AND conversation_id=$7::uuid AND delivery_status='queued'`, messageID, orgID, providerMessageID, state, detail, state == "unknown", conversationID)
	if err != nil {
		return fmt.Errorf("record reply outcome: %w", err)
	}
	if result.RowsAffected() != 1 {
		// Another finalizer or the stalled-send reconciler already advanced
		// this reservation. The message and draft transition together, so a
		// repeated finish must not reapply conversation counters.
		return nil
	}
	if state == "failed" {
		if draftID != "" {
			var draftResult pgconn.CommandTag
			if draftAutoState == "sending" {
				draftResult, err = tx.Exec(ctx, `UPDATE drafts SET auto_reply_state='failed',status='proposed',sent_message_id=NULL,rejection_reason=NULLIF($2,'') WHERE id=$1::uuid AND auto_reply_state='sending'`, draftID, detail)
			} else {
				draftResult, err = tx.Exec(ctx, `UPDATE drafts SET status='edited',sent_message_id=NULL,rejection_reason=NULLIF($2,'') WHERE id=$1::uuid AND status='approved' AND sent_message_id=$3::uuid`, draftID, detail, messageID)
			}
			if err != nil {
				return fmt.Errorf("restore failed reply draft for review: %w", err)
			}
			if draftResult.RowsAffected() != 1 {
				return errors.New("inbox: reserved draft changed before failed delivery was recorded")
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE message_attachments SET message_id=NULL,status='staged',expires_at=now()+interval '24 hours' WHERE message_id=$1::uuid AND status='stored'`, messageID); err != nil {
			return fmt.Errorf("release failed reply attachments: %w", err)
		}
		return nil
	}
	if draftID != "" {
		var draftResult pgconn.CommandTag
		switch state {
		case "unknown":
			if draftAutoState == "sending" {
				draftResult, err = tx.Exec(ctx, `UPDATE drafts SET auto_reply_state='unknown',status='cancelled',rejection_reason='delivery state unknown; reconcile before retry',sent_message_id=$2::uuid WHERE id=$1::uuid AND auto_reply_state='sending' AND sent_message_id=$2::uuid`, draftID, messageID)
			} else {
				draftResult, err = tx.Exec(ctx, `UPDATE drafts SET status='cancelled',rejection_reason='delivery state unknown; reconcile before retry',sent_message_id=$2::uuid WHERE id=$1::uuid AND status='approved' AND sent_message_id=$2::uuid`, draftID, messageID)
			}
		case "accepted_by_provider", "submitted":
			if draftAutoState == "sending" {
				draftResult, err = tx.Exec(ctx, `UPDATE drafts SET auto_reply_state='sent',status='sent',sent_message_id=$2::uuid WHERE id=$1::uuid AND auto_reply_state='sending' AND sent_message_id=$2::uuid`, draftID, messageID)
			} else {
				draftResult, err = tx.Exec(ctx, `UPDATE drafts SET status='sent',sent_message_id=$2::uuid WHERE id=$1::uuid AND status='approved' AND sent_message_id=$2::uuid`, draftID, messageID)
			}
		}
		if err != nil {
			return fmt.Errorf("finalize reply draft: %w", err)
		}
		if draftResult.RowsAffected() != 1 {
			return errors.New("inbox: reserved draft changed before delivery was recorded")
		}
	}
	clearUnread := false
	if state != "unknown" && sourceMessageID != "" {
		var latestInboundID string
		err = tx.QueryRow(ctx, `SELECT id::text FROM messages WHERE conversation_id=$1::uuid AND org_id=$2::uuid AND direction='inbound' ORDER BY received_at DESC,created_at DESC,id DESC LIMIT 1`, conversationID, orgID).Scan(&latestInboundID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		clearUnread = latestInboundID == sourceMessageID
	}
	if _, err = tx.Exec(ctx, `UPDATE conversations SET message_count=message_count+1,last_message_at=GREATEST(COALESCE(last_message_at,now()),now()),unread_count=CASE WHEN $3 THEN 0 ELSE unread_count END WHERE id=$1::uuid AND org_id=$2::uuid`, conversationID, orgID, clearUnread); err != nil {
		return err
	}
	if state != "unknown" && sourceMessageID != "" {
		if clearUnread {
			if _, err = tx.Exec(ctx, `UPDATE conversations SET status='waiting_customer' WHERE id=$1::uuid AND org_id=$2::uuid AND status='open'`, conversationID, orgID); err != nil {
				return err
			}
		}
	}
	return nil
}

// MarshalEnvelopeMetadata returns compact JSON suitable for deterministic
// payload hashing and private persistence alongside the RFC headers.
func MarshalEnvelopeMetadata(value any) json.RawMessage {
	encoded, err := json.Marshal(value)
	if err != nil {
		return nil
	}
	return encoded
}
