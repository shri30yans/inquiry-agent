package delivery

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/mail"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/zyphrlabs/inquiry-agent/internal/handling"
	"github.com/zyphrlabs/inquiry-agent/internal/integrations/email"
	_ "github.com/zyphrlabs/inquiry-agent/internal/integrations/email/imapsmtp"
	"github.com/zyphrlabs/inquiry-agent/internal/integrations/messaging"
	_ "github.com/zyphrlabs/inquiry-agent/internal/integrations/messaging/whatsappcloud"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/clock"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/observability"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/secrets"
)

// AutomaticReplySender delivers only drafts that the assistant service has
// explicitly queued after applying its safe-reply rules. It reserves the
// outbound message and claims the draft in one transaction before calling a
// provider, so worker retries cannot create a second send.
type AutomaticReplySender struct {
	q              db.Querier
	tx             ReplyTransactions
	replies        *ReplyCoordinator
	handlingPolicy handling.AutomaticReplyPolicy
	outboundEvents handling.OutboundEvents
	box            *secrets.Registry
	mail           email.Deps
	log            *observability.Logger
}

// NewAutomaticReplySender constructs the worker-side outbound sender.
func NewAutomaticReplySender(q db.Querier, tx ReplyTransactions, policy handling.AutomaticReplyPolicy, events handling.OutboundEvents, box *secrets.Registry, mail email.Deps, log *observability.Logger) (*AutomaticReplySender, error) {
	if q == nil || tx == nil || policy == nil || events == nil || box == nil {
		return nil, errors.New("delivery: automatic reply sender needs database, handling policy, outbound events, transactions and secret registry")
	}
	replies, err := NewReplyCoordinator(q, tx)
	if err != nil {
		return nil, err
	}
	return &AutomaticReplySender{q: q, tx: tx, replies: replies, handlingPolicy: policy, outboundEvents: events, box: box, mail: mail, log: log}, nil
}

func (s *AutomaticReplySender) SetWebsiteReplyPublisher(publisher WebsiteReplyPublisher) {
	s.replies.SetWebsiteReplyPublisher(publisher)
}

type automaticReply struct {
	DraftID, OrganizationID, ConversationID, SourceMessageID, RequestID                 string
	ReservedMessageID                                                                   string
	AccountID, Channel, Provider, Address, AccountSettings, OutboxStatus                string
	Contact, ContactName, Subject, Body, ThreadID, ProviderMessageID, InternetMessageID string
	OutboundInternetMessageID                                                           string
	References                                                                          []string
	Intent                                                                              string
	Source                                                                              string
	DisplayName, AccountReplyTo, AccountBCC, ListID                                     string
	Envelope                                                                            ReplyEnvelope
	LocallyPublished                                                                    bool
	FixedHandoff                                                                        bool
}

// SendPending claims and attempts at most limit queued safe replies. Provider
// calls happen outside the database transaction; uncertain sends are recorded
// as unknown and are never retried automatically.
func (s *AutomaticReplySender) SendPending(ctx context.Context, limit int) (int, error) {
	if limit <= 0 {
		return 0, errors.New("inbox: automatic reply batch limit must be positive")
	}
	ids, err := (automaticRepository{}).queuedIDs(ctx, s.q, limit)
	if err != nil {
		return 0, fmt.Errorf("inbox: list queued automatic replies: %w", err)
	}

	attempted := 0
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return attempted, err
		}
		item, claimed, err := s.claim(ctx, id)
		if err != nil {
			return attempted, err
		}
		if !claimed {
			continue
		}
		attempted++
		if item.LocallyPublished {
			continue
		}
		if err := s.deliver(ctx, item); err != nil {
			if s.log != nil {
				s.log.Error("automatic reply delivery failed", "conversation_id", item.ConversationID, "draft_id", item.DraftID, "error", secrets.Redact(err.Error()))
			}
		}
	}
	return attempted, nil
}

func (s *AutomaticReplySender) claim(ctx context.Context, draftID string) (automaticReply, bool, error) {
	var item automaticReply
	claimed := false
	err := s.tx.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		orgID, conversationID, ownerErr := (automaticRepository{}).draftOwner(ctx, tx, draftID)
		if err := ownerErr; err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			return err
		}
		locked, err := s.replies.LockReplyContext(ctx, tx, orgID, conversationID, draftID)
		if err != nil {
			if errors.Is(err, ErrDraftUnavailable) {
				return nil
			}
			return fmt.Errorf("inbox: lock automatic reply context: %w", err)
		}
		if locked.Draft == nil || locked.Draft.Status != "proposed" || locked.Draft.AutoState != "queued" || locked.Draft.SourceMessageID != locked.LatestInboundID {
			return nil
		}
		existingReply, err := (automaticRepository{}).existingReply(ctx, tx, orgID, conversationID, locked.LatestInboundID)
		if err != nil {
			return fmt.Errorf("inbox: check existing reply for automatic claim: %w", err)
		}
		if existingReply {
			if err := (automaticRepository{}).cancelExistingReply(ctx, tx, draftID, orgID); err != nil {
				return fmt.Errorf("inbox: cancel automatic reply superseded by an existing reply: %w", err)
			}
			return nil
		}
		decision, err := s.handlingPolicy.Decide(ctx, tx, orgID, conversationID, draftID, locked.LatestInboundID)
		if err != nil {
			return err
		}
		var knowledgeContext []byte
		err = pgx.ErrNoRows
		if decision.Path != handling.AutomaticReplySkip {
			record, knowledge, queryErr := (automaticRepository{}).pendingReply(ctx, tx, draftID, locked.LatestInboundID)
			err, knowledgeContext = queryErr, knowledge
			item.DraftID, item.OrganizationID, item.ConversationID, item.SourceMessageID, item.RequestID = record.DraftID, record.OrganizationID, record.ConversationID, record.SourceMessageID, record.RequestID
			item.Intent, item.Channel, item.AccountID, item.Provider, item.Address = record.Intent, record.Channel, record.AccountID, record.Provider, record.Address
			item.DisplayName, item.AccountReplyTo, item.AccountBCC, item.AccountSettings, item.OutboxStatus = record.DisplayName, record.AccountReplyTo, record.AccountBCC, record.AccountSettings, record.OutboxStatus
			item.Contact, item.ContactName, item.ListID, item.Subject, item.Body = record.Contact, record.ContactName, record.ListID, record.Subject, record.Body
			item.ThreadID, item.ProviderMessageID, item.InternetMessageID, item.References, item.Source = record.ThreadID, record.ProviderMessageID, record.InternetMessageID, record.References, record.Source
		}
		if errors.Is(err, pgx.ErrNoRows) {
			// A queued reply which is no longer safe remains available for review.
			isLatest, shouldEscalate, checkErr := handling.AutomaticHandoffState(ctx, tx, draftID, locked.LatestInboundID)
			if checkErr != nil {
				return fmt.Errorf("inbox: inspect skipped automatic reply: %w", checkErr)
			}
			newStatus := "proposed"
			if !isLatest {
				newStatus = "stale"
			}
			if updateErr := (automaticRepository{}).markSkipped(ctx, tx, draftID, newStatus); updateErr != nil {
				return updateErr
			}
			if shouldEscalate && isLatest {
				if updateErr := handling.MarkAutomaticHandoff(ctx, tx, s.outboundEvents, orgID, conversationID, locked.LatestInboundID, "Assistant needs team follow-up; channel could not deliver the automatic handoff"); updateErr != nil {
					return updateErr
				}
			}
			return nil
		}
		if err != nil {
			return fmt.Errorf("delivery: validate automatic reply before send: %w", err)
		}
		if decision.Path == handling.AutomaticReplyHandoff {
			item.Body = decision.Message
			item.FixedHandoff = true
		}
		if item.RequestID == "" {
			return errors.New("inbox: automatic reply has no stable request id")
		}
		if item.Intent == "answer" && item.Source == "agent" {
			if err := s.validateKnowledgeEvidence(ctx, tx, item.OrganizationID, knowledgeContext); err != nil {
				updateErr := (automaticRepository{}).updateDraftReason(ctx, tx, item.DraftID, "approved knowledge changed before automatic send; review before retry")
				if updateErr != nil {
					return updateErr
				}
				return nil
			}
		}
		if item.Channel == "email" {
			if _, recipientErr := automaticEmailRecipient(item.Contact, item.Address); recipientErr != nil {
				updateErr := (automaticRepository{}).updateDraftReason(ctx, tx, item.DraftID, "reply recipient is invalid or unsafe; review before sending")
				return updateErr
			}
		}
		item.Body = strings.TrimSpace(item.Body)
		item.Subject = automaticReplySubject(item.Subject)
		if item.Channel == "email" {
			item.OutboundInternetMessageID = NewInternetMessageID(item.Address)
		}
		to := []ReplyMailbox{{Address: item.Contact, DisplayName: item.ContactName}}
		if item.Channel == "email" {
			to[0], _ = automaticEmailMailbox(item.Contact, item.Address)
		}
		envelope := ReplyEnvelope{FromAddress: item.Address, FromName: item.DisplayName, To: to,
			InReplyTo: item.InternetMessageID, References: item.References, ListID: item.ListID,
			ThreadID: item.ThreadID}
		if parsed, parseErr := mail.ParseAddress(item.AccountReplyTo); parseErr == nil && parsed.Address != "" {
			envelope.ReplyTo = &ReplyMailbox{Address: parsed.Address, DisplayName: parsed.Name}
		}
		if parsed, parseErr := mail.ParseAddressList(item.AccountBCC); parseErr == nil {
			for _, mailbox := range parsed {
				envelope.Bcc = append(envelope.Bcc, ReplyMailbox{Address: mailbox.Address, DisplayName: mailbox.Name})
			}
		}
		item.Envelope = envelope
		reservation := ReplyReservation{OrganizationID: item.OrganizationID, ConversationID: item.ConversationID,
			AccountID: item.AccountID, Channel: item.Channel, Subject: item.Subject, Body: item.Body,
			AIGenerated: item.Source == "agent" && !item.FixedHandoff, ClientRequestID: item.RequestID, DraftID: item.DraftID,
			SourceMessageID: item.SourceMessageID, InternetMessageID: item.OutboundInternetMessageID, Envelope: envelope}
		var created bool
		item.ReservedMessageID, created, err = s.replies.ReserveAutomaticLocked(ctx, tx, reservation)
		if err != nil {
			return fmt.Errorf("inbox: reserve automatic outbound reply: %w", err)
		}
		if !created {
			updateErr := (automaticRepository{}).markReservationUnknown(ctx, tx, item.DraftID)
			return updateErr
		}
		claimed = true
		if item.Channel == "website" {
			if err := s.replies.FinishLocked(ctx, tx, item.OrganizationID, item.ConversationID, item.ReservedMessageID, "", "submitted", ""); err != nil {
				return fmt.Errorf("inbox: publish automatic website reply: %w", err)
			}
			item.LocallyPublished = true
		}
		if item.Intent == "team_followup" {
			if err := handling.MarkAutomaticHandoff(ctx, tx, s.outboundEvents, item.OrganizationID, item.ConversationID, item.SourceMessageID, "Assistant could not safely answer; team follow-up required"); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return automaticReply{}, false, err
	}
	return item, claimed, nil
}

func (s *AutomaticReplySender) deliver(ctx context.Context, item automaticReply) error {
	creds, err := s.credentials(ctx, item.AccountID)
	if err != nil {
		return s.finishFailure(ctx, item, "could not read channel credentials")
	}
	var providerMessageID, state, detail string
	switch item.Channel {
	case "email":
		recipient, recipientErr := automaticEmailMailbox(item.Contact, item.Address)
		if recipientErr != nil {
			return s.finishFailure(ctx, item, "email reply recipient is missing, invalid or belongs to this mailbox")
		}
		adapter, err := email.ForProviderWithDeps(item.Provider, s.mail)
		if err != nil {
			return s.finishFailure(ctx, item, "email provider is unavailable")
		}
		sender, ok := adapter.(email.Sender)
		if !ok {
			return s.finishFailure(ctx, item, "email provider cannot send")
		}
		result, sendErr := sender.Send(ctx,
			email.Account{ID: item.AccountID, OrgID: item.OrganizationID, Provider: item.Provider, Address: item.Address, Settings: json.RawMessage(item.AccountSettings)},
			email.Credentials{Values: creds},
			email.OutboundMessage{To: []email.Mailbox{{Address: recipient.Address, DisplayName: recipient.DisplayName}},
				Bcc: replyMailboxes(item.Envelope.Bcc), Subject: item.Subject, TextBody: item.Body,
				InternetMessageID: item.OutboundInternetMessageID, InReplyTo: item.Envelope.InReplyTo,
				References: item.References, ReplyToProviderThreadID: item.ThreadID,
				ReplyTo: emailMailbox(item.Envelope.ReplyTo), FromName: item.DisplayName,
				ListIDsForThreading: item.ListID},
		)
		state, providerMessageID, detail = result.State.String(), result.ProviderMessageID, result.Detail
		if sendErr != nil && state != "unknown" {
			state = "failed"
		}
	case "whatsapp":
		adapter, err := messaging.ForProviderWithDeps(item.Provider, messaging.Deps{Clock: clock.Real{}, Log: s.log})
		if err != nil {
			return s.finishFailure(ctx, item, "WhatsApp provider is unavailable")
		}
		sender, ok := adapter.(messaging.Sender)
		if !ok {
			return s.finishFailure(ctx, item, "WhatsApp provider cannot send")
		}
		result, sendErr := sender.Send(ctx,
			messaging.Account{ID: item.AccountID, OrgID: item.OrganizationID, Provider: item.Provider, Address: item.Address, Settings: json.RawMessage(item.AccountSettings)},
			messaging.Credentials{AccessToken: creds["whatsapp_access_token"], WebhookVerifyToken: creds["whatsapp_webhook_verify_token"]},
			messaging.OutboundMessage{To: messaging.Contact{Address: item.Contact}, Text: item.Body, ReplyToProviderMessageID: item.ProviderMessageID},
		)
		state, providerMessageID, detail = result.State.String(), result.ProviderMessageID, result.Detail
		if sendErr != nil && state != "unknown" {
			state = "failed"
		}
	default:
		return s.finishFailure(ctx, item, "unsupported channel")
	}
	if state == "rejected" {
		state = "failed"
	}
	if err := s.finish(ctx, item, providerMessageID, state, detail); err != nil {
		return err
	}
	if state == "failed" || state == "rejected" {
		return errors.New("provider did not accept automatic reply")
	}
	return nil
}

func automaticEmailRecipient(replyTo, ownAddress string) (string, error) {
	mailbox, err := automaticEmailMailbox(replyTo, ownAddress)
	if err != nil {
		return "", err
	}
	return mailbox.Address, nil
}

func automaticEmailMailbox(replyTo, ownAddress string) (ReplyMailbox, error) {
	addresses, err := mail.ParseAddressList(strings.TrimSpace(replyTo))
	if err != nil || len(addresses) != 1 {
		return ReplyMailbox{}, errors.New("email reply must have exactly one valid reply recipient")
	}
	address := strings.TrimSpace(addresses[0].Address)
	if !strings.Contains(address, "@") || strings.EqualFold(address, strings.TrimSpace(ownAddress)) {
		return ReplyMailbox{}, errors.New("email reply recipient is invalid or belongs to this mailbox")
	}
	local := strings.ToLower(strings.SplitN(address, "@", 2)[0])
	if local == "no-reply" || local == "noreply" || local == "mailer-daemon" || local == "postmaster" {
		return ReplyMailbox{}, errors.New("email reply recipient cannot accept replies")
	}
	return ReplyMailbox{Address: address, DisplayName: addresses[0].Name}, nil
}

func replyMailboxes(mailboxes []ReplyMailbox) []email.Mailbox {
	out := make([]email.Mailbox, 0, len(mailboxes))
	for _, mailbox := range mailboxes {
		out = append(out, email.Mailbox{Address: mailbox.Address, DisplayName: mailbox.DisplayName})
	}
	return out
}

func emailMailbox(mailbox *ReplyMailbox) *email.Mailbox {
	if mailbox == nil {
		return nil
	}
	return &email.Mailbox{Address: mailbox.Address, DisplayName: mailbox.DisplayName}
}

func (s *AutomaticReplySender) credentials(ctx context.Context, accountID string) (map[string]string, error) {
	ciphertexts, err := (automaticRepository{}).credentials(ctx, s.q, accountID)
	if err != nil {
		return nil, err
	}
	values := make(map[string]string, len(ciphertexts))
	for key, ciphertext := range ciphertexts {
		value, err := s.box.Open(ciphertext)
		if err != nil {
			return nil, err
		}
		values[key] = value
	}
	return values, nil
}

func (s *AutomaticReplySender) finishFailure(ctx context.Context, item automaticReply, detail string) error {
	if err := s.finish(ctx, item, "", "failed", detail); err != nil {
		return err
	}
	return fmt.Errorf("automatic reply not sent: %s", detail)
}

func (s *AutomaticReplySender) finish(ctx context.Context, item automaticReply, providerMessageID, state, detail string) error {
	if state == "rejected" {
		state = "failed"
	}
	return s.replies.Finish(ctx, item.OrganizationID, item.ConversationID, item.ReservedMessageID, providerMessageID, state, strings.TrimSpace(detail))
}

func (s *AutomaticReplySender) validateKnowledgeEvidence(ctx context.Context, tx db.Querier, orgID string, encoded []byte) error {
	var facts []knowledgeFact
	if err := json.Unmarshal(encoded, &facts); err != nil || len(facts) == 0 {
		return errors.New("inbox: automatic answer has no stored knowledge evidence")
	}
	idsToLock := make([]string, 0, len(facts))
	for _, item := range facts {
		if ids.Validate(item.ID) != nil || item.Version < 1 || item.Body == "" {
			return errors.New("inbox: automatic answer has invalid knowledge evidence")
		}
		idsToLock = append(idsToLock, item.ID)
	}
	sort.Strings(idsToLock)
	currentRows, err := (automaticRepository{}).knowledge(ctx, tx, orgID, idsToLock)
	if err != nil {
		return err
	}
	current := make(map[string]knowledgeFact, len(facts))
	for _, item := range currentRows {
		current[item.ID] = item
	}
	for _, saved := range facts {
		if live, ok := current[saved.ID]; !ok || live.Version != saved.Version || live.Body != saved.Body {
			return errors.New("inbox: automatic answer knowledge evidence is no longer current")
		}
	}
	return nil
}

func automaticReplySubject(subject string) string {
	subject = strings.TrimSpace(subject)
	if subject == "" || strings.HasPrefix(strings.ToLower(subject), "re:") {
		return subject
	}
	return "Re: " + subject
}
