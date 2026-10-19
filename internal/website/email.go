package website

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/zyphrlabs/inquiry-agent/internal/contacts"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

const websiteLiveSessionWindow = 5 * time.Minute

var ErrWebsiteEmailUnavailable = errors.New("website: conversation email is unavailable")

type VisitorEmailReceipt struct {
	State     string    `json:"state"`
	OptedInAt time.Time `json:"opted_in_at"`
}

// EmailConversation records an explicit opt-in and an encrypted transcript
// intent in the same transaction after contacts validates and stores the email.
func (s *WebsiteService) EmailConversation(ctx context.Context, token, origin, rawEmail string) error {
	email := strings.ToLower(strings.TrimSpace(rawEmail))
	address, err := mail.ParseAddress(email)
	if err != nil || address.Address != email || len(email) > 320 {
		return contacts.FieldErrors{"email": "Enter a valid email address."}
	}
	if s.email == nil {
		return ErrWebsiteEmailUnavailable
	}
	canonical, err := normalizeWebsiteOrigin(origin, s.allowLocalHTTP)
	if err != nil {
		return ErrWebsiteSessionInvalid
	}
	tokenHash, err := websiteTokenHash(token)
	if err != nil {
		return ErrWebsiteSessionInvalid
	}
	scope, err := resolveWebsiteSession(ctx, s.q, tokenHash, canonical, false, s.allowLocalHTTP)
	if err != nil || scope.VisitorID == "" {
		return ErrWebsiteSessionInvalid
	}
	savedOptinEmail, err := (emailRepository{}).OptedInEmail(ctx, s.q, scope)
	if err != nil {
		return fmt.Errorf("website: check existing email opt-in: %w", err)
	}
	if savedOptinEmail != nil && *savedOptinEmail != email {
		return ErrWebsiteEmailUnavailable
	}
	if _, err := s.contacts.SaveSelfReportedWebsiteFields(ctx, scope.OrganizationID, scope.AccountID, scope.ConversationID, contacts.SelfReportedWebsiteFields{Email: email}); err != nil {
		return err
	}
	return s.tx.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		locked, err := resolveWebsiteSession(ctx, tx, tokenHash, canonical, true, s.allowLocalHTTP)
		if err != nil || locked.ConversationID != scope.ConversationID || locked.VisitorID == "" {
			return ErrWebsiteSessionInvalid
		}
		optIn, err := (emailRepository{}).LockEmailOptIn(ctx, tx, locked)
		if err != nil {
			return fmt.Errorf("website: lock visitor email opt-in: %w", err)
		}
		if optIn.OptedAt != nil && (optIn.Email == nil || *optIn.Email != email) {
			return ErrWebsiteEmailUnavailable
		}
		if optIn.OptedAt != nil {
			return nil
		}
		if err := (emailRepository{}).UpdateVisitorLastSeen(ctx, tx, locked.VisitorID, s.clk.Now().UTC()); err != nil {
			return fmt.Errorf("website: record email opt-in activity: %w", err)
		}
		if err := (emailRepository{}).SaveEmailOptIn(ctx, tx, locked, email, s.clk.Now().UTC()); err != nil {
			return fmt.Errorf("website: record visitor email opt-in: %w", err)
		}
		transcript, site, err := visitorTranscript(ctx, tx, locked)
		if err != nil {
			return err
		}
		key := transcriptEmailKey(locked.ConversationID, email)
		if _, err := s.email.EnqueueWebsiteConversation(ctx, tx, key, email, site, transcript); err != nil {
			return fmt.Errorf("website: enqueue conversation transcript: %w", err)
		}
		return nil
	})
}

func visitorTranscript(ctx context.Context, tx db.Querier, scope WebsiteSessionScope) (string, string, error) {
	site, messages, err := (emailRepository{}).Transcript(ctx, tx, scope)
	if err != nil {
		return "", "", fmt.Errorf("website: load customer-visible transcript: %w", err)
	}
	var transcript strings.Builder
	for _, message := range messages {
		if message.Direction == "inbound" {
			transcript.WriteString("You: ")
		} else {
			transcript.WriteString(site + ": ")
		}
		transcript.WriteString(message.Body)
		transcript.WriteString("\n\n")
	}
	if transcript.Len() == 0 {
		transcript.WriteString("No messages yet.")
	}
	return strings.TrimSpace(transcript.String()), site, nil
}

func (s *WebsiteService) WebsiteReplyPublished(ctx context.Context, tx db.Querier, org, conversationID, messageID string) error {
	reply, err := (emailRepository{}).OptedInReply(ctx, tx, org, conversationID, messageID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("website: load opted-in visitor reply: %w", err)
	}
	if s.email == nil {
		return ErrWebsiteEmailUnavailable
	}
	if s.clk.Now().UTC().Sub(reply.LastSeen.UTC()) < websiteLiveSessionWindow {
		return nil
	}
	key := replyEmailKey(conversationID, messageID, reply.Recipient)
	if _, err := s.email.EnqueueWebsiteReply(ctx, tx, key, reply.Recipient, reply.Body); err != nil {
		return fmt.Errorf("website: enqueue offline reply: %w", err)
	}
	return nil
}

func (s *WebsiteService) EmailReceipt(ctx context.Context, org, conversationID string) (*VisitorEmailReceipt, error) {
	email, optedAt, err := (emailRepository{}).EmailReceipt(ctx, s.q, org, conversationID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("website: load visitor email receipt: %w", err)
	}
	if s.email == nil {
		return nil, ErrWebsiteEmailUnavailable
	}
	key := transcriptEmailKey(conversationID, email)
	status, found, err := s.email.WebsiteEmailStatus(ctx, key)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, nil
	}
	state := "failed"
	switch status {
	case "pending", "processing":
		state = "queued"
	case "sent":
		state = "sent"
	}
	return &VisitorEmailReceipt{State: state, OptedInAt: optedAt}, nil
}

func transcriptEmailKey(conversationID, email string) string {
	hash := sha256.Sum256([]byte(strings.ToLower(email)))
	return "website-transcript:" + conversationID + ":" + hex.EncodeToString(hash[:12])
}

func replyEmailKey(conversationID, messageID, email string) string {
	hash := sha256.Sum256([]byte(strings.ToLower(email)))
	return "website-reply:" + conversationID + ":" + messageID + ":" + hex.EncodeToString(hash[:8])
}
