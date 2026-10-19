package delivery

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/zyphrlabs/inquiry-agent/internal/handling"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

var (
	ErrDraftUnavailable     = handling.ErrDraftUnavailable
	ErrDraftStale           = errors.New("inbox: assistant draft was generated for an older inbound message")
	ErrReplyConflict        = errors.New("inbox: reply request id is already bound to a different payload")
	ErrReplyInFlight        = errors.New("inbox: assistant draft already has a send in progress")
	ErrOrganizationInactive = handling.ErrOrganizationInactive
)

// ReplyMailbox is the address record persisted as part of a send intent.
type ReplyMailbox struct {
	Address     string `json:"address"`
	DisplayName string `json:"display_name,omitempty"`
}

// ReplyEnvelope holds the complete recipient and threading fields which must
// be fixed before a provider call starts.
type ReplyEnvelope struct {
	FromAddress string          `json:"from_address"`
	FromName    string          `json:"from_name,omitempty"`
	To          []ReplyMailbox  `json:"to,omitempty"`
	Cc          []ReplyMailbox  `json:"cc,omitempty"`
	Bcc         []ReplyMailbox  `json:"bcc,omitempty"`
	ReplyTo     *ReplyMailbox   `json:"reply_to,omitempty"`
	InReplyTo   string          `json:"in_reply_to,omitempty"`
	References  []string        `json:"references,omitempty"`
	ListID      string          `json:"list_id,omitempty"`
	ThreadID    string          `json:"thread_id,omitempty"`
	Metadata    json.RawMessage `json:"metadata,omitempty"`
}

type lockedDraft struct {
	status, autoState, channel, sourceMessageID, body, autoRequestID, source string
}

type lockedReplyContext struct {
	latestInboundID string
	draft           *lockedDraft
}

// reserveLocked creates the immutable outbound message and claims its draft in
// the same transaction. The caller must lock the conversation before the
// draft, and must do all provider I/O after the transaction commits.
func (c *ReplyCoordinator) reserveLocked(ctx context.Context, tx db.Querier, in ReplyReservation, automatic bool) (string, bool, error) {
	locked, err := c.lockReplyContext(ctx, tx, in.OrganizationID, in.ConversationID, in.DraftID)
	if err != nil {
		return "", false, err
	}
	if locked.draft != nil && !automatic {
		in.AIGenerated = locked.draft.source == "agent" || locked.draft.source == "agent_edited_by_human"
	}
	if in.ClientRequestID == "" {
		return "", false, errors.New("inbox: reply reservation needs a stable request id")
	}
	if in.InternetMessageID == "" && in.Channel == "email" {
		in.InternetMessageID = newInternetMessageID(in.Envelope.FromAddress)
	}
	if messageID, _, exists, err := findReplyIntent(ctx, tx, in); err != nil || exists {
		return messageID, false, err
	}
	if in.SourceMessageID == "" {
		in.SourceMessageID = locked.latestInboundID
	}
	if locked.latestInboundID == "" || in.SourceMessageID != locked.latestInboundID {
		return "", false, ErrDraftStale
	}
	in.AttachmentIDs = normalizeAttachmentIDs(in.AttachmentIDs)
	intentHash, err := hashReplyIntent(in)
	if err != nil {
		return "", false, err
	}
	if in.DraftID != "" {
		if locked.draft == nil || locked.draft.sourceMessageID != locked.latestInboundID || locked.draft.channel != in.Channel {
			return "", false, ErrDraftStale
		}
		if automatic {
			if locked.draft.status != "proposed" || locked.draft.autoState != "queued" || locked.draft.autoRequestID != in.ClientRequestID {
				return "", false, ErrDraftUnavailable
			}
		} else {
			if in.ReviewerID == "" {
				return "", false, errors.New("inbox: draft reservation needs a human reviewer")
			}
			if locked.draft.autoState == "sending" || locked.draft.status == "approved" {
				return "", false, ErrReplyInFlight
			}
			if locked.draft.status != "proposed" && locked.draft.status != "edited" {
				return "", false, ErrDraftUnavailable
			}
			if locked.draft.autoState == "unknown" || locked.draft.autoState == "sent" {
				return "", false, ErrDraftUnavailable
			}
		}
	}
	if !automatic {
		activeOutbound, checkErr := (replyRepository{}).existsActiveOutbound(ctx, tx, in.OrganizationID, in.ConversationID, in.SourceMessageID)
		err = checkErr
		if err != nil {
			return "", false, err
		}
		if activeOutbound {
			return "", false, ErrReplyInFlight
		}
	}
	messageID, err := insertReplyIntent(ctx, tx, in, intentHash)
	if err != nil {
		return "", false, fmt.Errorf("inbox: reserve outbound reply: %w", err)
	}
	if in.DraftID != "" {
		if automatic {
			rows, updateErr := (replyRepository{}).claimAutomaticDraft(ctx, tx, in, messageID, contentHash(in.Body))
			if updateErr != nil {
				return "", false, fmt.Errorf("inbox: claim automatic reply draft: %w", updateErr)
			}
			if rows != 1 {
				return "", false, ErrDraftUnavailable
			}
		} else {
			autoState := locked.draft.autoState
			if autoState == "queued" {
				autoState = "skipped"
			}
			source := locked.draft.source
			if locked.draft.body != in.Body || locked.draft.autoState == "queued" {
				if source != "known_answer" {
					source = "agent_edited_by_human"
				}
			}
			rows, updateErr := (replyRepository{}).approveDraft(ctx, tx, in, messageID, source, autoState, contentHash(in.Body))
			if updateErr != nil {
				return "", false, fmt.Errorf("inbox: approve and claim reply draft: %w", updateErr)
			}
			if rows != 1 {
				return "", false, ErrDraftUnavailable
			}
		}
	}
	if !automatic {
		if updateErr := (replyRepository{}).cancelQueuedDrafts(ctx, tx, in); updateErr != nil {
			return "", false, fmt.Errorf("inbox: cancel queued automatic replies superseded by manual reply: %w", updateErr)
		}
	}
	if len(in.AttachmentIDs) != 0 {
		rows, updateErr := (replyRepository{}).linkReservedAttachments(ctx, tx, in.AttachmentIDs, in.OrganizationID, in.ConversationID, messageID, false)
		if updateErr != nil {
			return "", false, fmt.Errorf("inbox: link outbound reply attachments: %w", updateErr)
		}
		if rows != int64(len(in.AttachmentIDs)) {
			return "", false, ErrInvalidAttachmentSelection
		}
	}
	return messageID, true, nil
}

// CheckReplay compares a request against an already persisted send intent. It
// runs before attachment staging or provider setup on the HTTP path.
func (c *ReplyCoordinator) CheckReplay(ctx context.Context, in ReplyReservation) (RecordedReply, bool, error) {
	_, state, found, err := findReplyIntent(ctx, c.q, in)
	if err != nil {
		return RecordedReply{}, found, err
	}
	if !found {
		return RecordedReply{}, false, nil
	}
	return RecordedReply{ConversationID: in.ConversationID, State: state}, true, nil
}

func findReplyIntent(ctx context.Context, tx db.Querier, in ReplyReservation) (string, string, bool, error) {
	if in.DraftID != "" {
		source, err := (replyRepository{}).draftSource(ctx, tx, in)
		if err != nil {
			return "", "", false, err
		}
		in.AIGenerated = source == "agent" || source == "agent_edited_by_human"
	}

	record, err := (replyRepository{}).existingIntent(ctx, tx, in.OrganizationID, in.ClientRequestID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", false, nil
	}
	if err != nil {
		return "", "", false, err
	}
	candidate := in
	candidate.AccountID = record.AccountID
	candidate.Channel = record.Channel
	candidate.SourceMessageID = record.SourceMessageID
	if len(record.Headers) != 0 {
		var saved struct {
			SendMetadata struct {
				SendEnvelope json.RawMessage `json:"send_envelope"`
			} `json:"send_metadata"`
		}
		if err := json.Unmarshal(record.Headers, &saved); err == nil && len(saved.SendMetadata.SendEnvelope) != 0 {
			var envelope ReplyEnvelope
			if err := json.Unmarshal(saved.SendMetadata.SendEnvelope, &envelope); err != nil {
				return "", "", true, fmt.Errorf("inbox: decode saved reply envelope: %w", err)
			}
			candidate.Envelope = envelope
		}
	}
	intentHash, err := hashReplyIntent(candidate)
	if err != nil {
		return "", "", true, err
	}
	if record.ConversationID != in.ConversationID || len(record.Hash) != len(intentHash) || !bytes.Equal(record.Hash, intentHash[:]) {
		return "", record.State, true, ErrReplyConflict
	}
	return record.MessageID, record.State, true, nil
}

func (c *ReplyCoordinator) lockReplyContext(ctx context.Context, tx db.Querier, orgID, conversationID, draftID string) (lockedReplyContext, error) {
	if err := (replyRepository{}).lockConversation(ctx, tx, conversationID, orgID); err != nil {
		return lockedReplyContext{}, err
	}
	var out lockedReplyContext
	if draftID != "" {
		draftValue, err := (replyRepository{}).lockDraft(ctx, tx, draftID, orgID, conversationID)
		if errors.Is(err, pgx.ErrNoRows) {
			return lockedReplyContext{}, ErrDraftUnavailable
		}
		if err != nil {
			return lockedReplyContext{}, err
		}
		out.draft = &draftValue
	}
	organizationStatus, err := (replyRepository{}).organizationStatus(ctx, tx, orgID)
	if err != nil {
		return lockedReplyContext{}, err
	}
	if organizationStatus != "active" {
		return lockedReplyContext{}, ErrOrganizationInactive
	}
	out.latestInboundID, err = (replyRepository{}).latestInbound(ctx, tx, conversationID, orgID)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return lockedReplyContext{}, err
	}
	return out, nil
}
