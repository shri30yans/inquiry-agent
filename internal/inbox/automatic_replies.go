package inbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/mail"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"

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
	q       db.Querier
	tx      ReplyTransactions
	replies *ReplyCoordinator
	box     *secrets.Registry
	mail    email.Deps
	log     *observability.Logger
}

// NewAutomaticReplySender constructs the worker-side outbound sender.
func NewAutomaticReplySender(q db.Querier, tx ReplyTransactions, box *secrets.Registry, mail email.Deps, log *observability.Logger) (*AutomaticReplySender, error) {
	if q == nil || tx == nil || box == nil {
		return nil, errors.New("inbox: automatic reply sender needs database, transactions and secret registry")
	}
	replies, err := NewReplyCoordinator(q, tx)
	if err != nil {
		return nil, err
	}
	return &AutomaticReplySender{q: q, tx: tx, replies: replies, box: box, mail: mail, log: log}, nil
}

type automaticReply struct {
	DraftID, OrganizationID, ConversationID, SourceMessageID, RequestID                 string
	ReservedMessageID                                                                   string
	AccountID, Channel, Provider, Address, AccountSettings, OutboxStatus                string
	Contact, ContactName, Subject, Body, ThreadID, ProviderMessageID, InternetMessageID string
	OutboundInternetMessageID                                                           string
	References                                                                          []string
	Intent                                                                              string
	DisplayName, AccountReplyTo, AccountBCC, ListID                                     string
	Envelope                                                                            ReplyEnvelope
	LocallyPublished                                                                    bool
}

// SendPending claims and attempts at most limit queued safe replies. Provider
// calls happen outside the database transaction; uncertain sends are recorded
// as unknown and are never retried automatically.
func (s *AutomaticReplySender) SendPending(ctx context.Context, limit int) (int, error) {
	if limit <= 0 {
		return 0, errors.New("inbox: automatic reply batch limit must be positive")
	}
	rows, err := s.q.Query(ctx, `SELECT id::text FROM drafts WHERE auto_reply_state='queued' ORDER BY created_at,id LIMIT $1`, limit)
	if err != nil {
		return 0, fmt.Errorf("inbox: list queued automatic replies: %w", err)
	}
	ids := make([]string, 0, limit)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, fmt.Errorf("inbox: scan queued automatic reply: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, fmt.Errorf("inbox: read queued automatic replies: %w", err)
	}
	rows.Close()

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
	err := s.tx.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		var orgID, conversationID string
		if err := tx.QueryRow(ctx, `SELECT org_id::text,conversation_id::text FROM drafts WHERE id=$1::uuid`, draftID).Scan(&orgID, &conversationID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			return err
		}
		locked, err := s.replies.lockReplyContext(ctx, tx, orgID, conversationID, draftID)
		if err != nil {
			if errors.Is(err, ErrDraftUnavailable) {
				return nil
			}
			return fmt.Errorf("inbox: lock automatic reply context: %w", err)
		}
		if locked.draft == nil || locked.draft.status != "proposed" || locked.draft.autoState != "queued" || locked.draft.sourceMessageID != locked.latestInboundID {
			return nil
		}
		var existingReply bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(
			SELECT 1 FROM messages WHERE org_id=$1::uuid AND conversation_id=$2::uuid
			  AND source_message_id=$3::uuid AND direction='outbound'
			  AND delivery_status IN ('queued','submitted','accepted_by_provider','delivered','read','unknown')
		)`, orgID, conversationID, locked.latestInboundID).Scan(&existingReply); err != nil {
			return fmt.Errorf("inbox: check existing reply for automatic claim: %w", err)
		}
		if existingReply {
			if _, err := tx.Exec(ctx, `UPDATE drafts SET status='cancelled',auto_reply_state='skipped',
				rejection_reason='superseded by an existing reply'
				WHERE id=$1::uuid AND org_id=$2::uuid AND auto_reply_state='queued'`, draftID, orgID); err != nil {
				return fmt.Errorf("inbox: cancel automatic reply superseded by an existing reply: %w", err)
			}
			return nil
		}
		var knowledgeContext []byte
		err = tx.QueryRow(ctx, `
			SELECT d.id::text,d.org_id::text,d.conversation_id::text,d.source_message_id::text,
			       COALESCE(d.auto_request_id::text,''),d.reply_intent,d.channel,
			       c.account_id::text,a.provider,a.from_address::text,COALESCE(a.display_name,''),
		       COALESCE(a.reply_to::text,''),COALESCE(a.bcc_address::text,''),a.settings,a.outbox_status,
		       COALESCE(NULLIF(m.headers->>'Reply-To',''),m.from_addr::text,''),COALESCE(m.from_name,''),
		       COALESCE(m.headers->>'List-Id',''),c.subject,
		       CASE WHEN d.reply_intent='team_followup' THEN s.handoff_message ELSE d.body_text END,
		       COALESCE(c.provider_thread_id,''),COALESCE(m.provider_message_id,''),COALESCE(m.internet_message_id,''),m.thread_references,
		       d.knowledge_context
		FROM drafts d
		JOIN conversations c ON c.id=d.conversation_id AND c.org_id=d.org_id
		JOIN channel_accounts a ON a.id=c.account_id AND a.org_id=c.org_id AND a.status='active'
		JOIN assistant_channel_policies s ON s.org_id=d.org_id AND s.channel=d.channel
		JOIN messages m ON m.id=d.source_message_id AND m.org_id=d.org_id AND m.conversation_id=c.id AND m.direction='inbound'
		WHERE d.id=$1::uuid AND d.status='proposed' AND d.auto_reply_state='queued'
		  AND c.status='open' AND c.human_takeover=false
		  AND s.reply_mode='safe_auto'
		  AND d.policy_snapshot=jsonb_build_object('reply_mode',s.reply_mode,'instructions',s.instructions,'handoff_message',s.handoff_message)
		  AND m.id=$2::uuid
		  AND inbound_workflows_ready(m.id,m.org_id)
		  AND (d.channel<>'whatsapp' OR (m.sent_at<=now() AND m.sent_at>now()-interval '24 hours'))
		  AND (d.channel<>'email' OR (
		       m.from_addr IS NOT NULL
		       AND lower(btrim(COALESCE(NULLIF(m.headers->>'Reply-To',''),m.from_addr::text)))<>lower(btrim(a.from_address::text))
		       AND lower(COALESCE(NULLIF(m.headers->>'Auto-Submitted',''),'no'))='no'
		       AND NULLIF(btrim(m.headers->>'List-Id'),'') IS NULL
		       AND lower(split_part(COALESCE(NULLIF(m.headers->>'Reply-To',''),m.from_addr::text),'@',1)) NOT IN ('no-reply','noreply','mailer-daemon','postmaster')
		       AND position(lower(btrim(a.from_address::text)) in lower(COALESCE(NULLIF(m.headers->>'Reply-To',''),m.from_addr::text)))=0
		  ))
		  AND (d.channel<>'email' OR a.outbox_status='connected')
		FOR UPDATE OF s,a
		`, draftID, locked.latestInboundID).Scan(
			&item.DraftID, &item.OrganizationID, &item.ConversationID, &item.SourceMessageID,
			&item.RequestID, &item.Intent, &item.Channel, &item.AccountID, &item.Provider,
			&item.Address, &item.DisplayName, &item.AccountReplyTo, &item.AccountBCC,
			&item.AccountSettings, &item.OutboxStatus, &item.Contact, &item.ContactName, &item.ListID,
			&item.Subject, &item.Body, &item.ThreadID, &item.ProviderMessageID, &item.InternetMessageID,
			&item.References, &knowledgeContext)
		if errors.Is(err, pgx.ErrNoRows) {
			// A queued reply which is no longer safe remains available for review.
			var isLatest, shouldEscalate bool
			checkErr := tx.QueryRow(ctx, `SELECT d.source_message_id=$2::uuid,
			       d.reply_intent='team_followup' AND c.status='open' AND c.human_takeover=false
			         AND s.reply_mode='safe_auto'
			FROM drafts d JOIN conversations c ON c.id=d.conversation_id AND c.org_id=d.org_id
			JOIN assistant_channel_policies s ON s.org_id=d.org_id AND s.channel=d.channel
			WHERE d.id=$1::uuid AND d.auto_reply_state='queued'`, draftID, locked.latestInboundID).
				Scan(&isLatest, &shouldEscalate)
			if errors.Is(checkErr, pgx.ErrNoRows) {
				return nil
			}
			if checkErr != nil {
				return fmt.Errorf("inbox: inspect skipped automatic reply: %w", checkErr)
			}
			newStatus := "proposed"
			if !isLatest {
				newStatus = "stale"
			}
			if _, updateErr := tx.Exec(ctx, `UPDATE drafts SET auto_reply_state='skipped',status=$2 WHERE id=$1::uuid AND auto_reply_state='queued'`, draftID, newStatus); updateErr != nil {
				return updateErr
			}
			if shouldEscalate && isLatest {
				if _, updateErr := tx.Exec(ctx, `UPDATE conversations SET status='needs_attention',human_takeover=true,resolved_at=NULL WHERE id=$1::uuid AND org_id=$2::uuid`, conversationID, orgID); updateErr != nil {
					return fmt.Errorf("inbox: escalate handoff that could not be delivered: %w", updateErr)
				}
				if _, updateErr := tx.Exec(ctx, `INSERT INTO conversation_escalations(org_id,conversation_id,source_message_id,reason,sla_due_at)
					SELECT $1::uuid,$2::uuid,$3::uuid,$4,NULL WHERE NOT EXISTS
					(SELECT 1 FROM conversation_escalations WHERE source_message_id=$3::uuid)`, orgID, conversationID, locked.latestInboundID, "Assistant needs team follow-up; channel could not deliver the automatic handoff"); updateErr != nil {
					return fmt.Errorf("inbox: record undelivered automatic handoff: %w", updateErr)
				}
			}
			return nil
		}
		if err != nil {
			return fmt.Errorf("inbox: validate automatic reply before send: %w", err)
		}
		if item.RequestID == "" {
			return errors.New("inbox: automatic reply has no stable request id")
		}
		if item.Intent == "answer" {
			if err := s.validateKnowledgeEvidence(ctx, tx, item.OrganizationID, knowledgeContext); err != nil {
				_, updateErr := tx.Exec(ctx, `UPDATE drafts SET auto_reply_state='skipped',status='proposed',rejection_reason='approved knowledge changed before automatic send; review before retry' WHERE id=$1::uuid AND auto_reply_state='queued'`, item.DraftID)
				if updateErr != nil {
					return updateErr
				}
				return nil
			}
		}
		if item.Channel == "email" {
			if _, recipientErr := automaticEmailRecipient(item.Contact, item.Address); recipientErr != nil {
				_, updateErr := tx.Exec(ctx, `UPDATE drafts SET auto_reply_state='skipped',status='proposed',rejection_reason='reply recipient is invalid or unsafe; review before sending' WHERE id=$1::uuid AND auto_reply_state='queued'`, item.DraftID)
				return updateErr
			}
		}
		item.Body = strings.TrimSpace(item.Body)
		item.Subject = automaticReplySubject(item.Subject)
		if item.Channel == "email" {
			item.OutboundInternetMessageID = newInternetMessageID(item.Address)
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
			AIGenerated: true, ClientRequestID: item.RequestID, DraftID: item.DraftID,
			SourceMessageID: item.SourceMessageID, InternetMessageID: item.OutboundInternetMessageID, Envelope: envelope}
		var created bool
		item.ReservedMessageID, created, err = s.replies.reserveLocked(ctx, tx, reservation, true)
		if err != nil {
			return fmt.Errorf("inbox: reserve automatic outbound reply: %w", err)
		}
		if !created {
			_, updateErr := tx.Exec(ctx, `UPDATE drafts SET auto_reply_state='unknown',status='cancelled',rejection_reason='automatic send reservation already exists; reconcile before retry' WHERE id=$1::uuid AND auto_reply_state='queued'`, item.DraftID)
			return updateErr
		}
		if item.Channel == "website" {
			if err := s.replies.finishLocked(ctx, tx, item.OrganizationID, item.ConversationID, item.ReservedMessageID, "", "submitted", ""); err != nil {
				return fmt.Errorf("inbox: publish automatic website reply: %w", err)
			}
			item.LocallyPublished = true
		}
		if item.Intent == "team_followup" {
			if _, err := tx.Exec(ctx, `UPDATE conversations SET status='needs_attention',human_takeover=true,resolved_at=NULL WHERE id=$1::uuid AND org_id=$2::uuid`, item.ConversationID, item.OrganizationID); err != nil {
				return fmt.Errorf("inbox: route automatic handoff to team: %w", err)
			}
			if _, err := tx.Exec(ctx, `INSERT INTO conversation_escalations(org_id,conversation_id,source_message_id,reason,sla_due_at)
				SELECT $1::uuid,$2::uuid,$3::uuid,$4,NULL WHERE NOT EXISTS
				(SELECT 1 FROM conversation_escalations WHERE source_message_id=$3::uuid)`, item.OrganizationID, item.ConversationID, item.SourceMessageID, "Assistant could not safely answer; team follow-up required"); err != nil {
				return fmt.Errorf("inbox: record automatic handoff: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		return automaticReply{}, false, err
	}
	return item, item.DraftID != "", nil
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
	rows, err := s.q.Query(ctx, `SELECT credential_key,secret_ciphertext FROM channel_credentials WHERE account_id=$1::uuid`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	values := make(map[string]string)
	for rows.Next() {
		var key, ciphertext string
		if err := rows.Scan(&key, &ciphertext); err != nil {
			return nil, err
		}
		value, err := s.box.Open(ciphertext)
		if err != nil {
			return nil, err
		}
		values[key] = value
	}
	if err := rows.Err(); err != nil {
		return nil, err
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
	type fact struct {
		ID      string `json:"id"`
		Version int    `json:"version"`
		Body    string `json:"body"`
	}
	var facts []fact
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
	rows, err := tx.Query(ctx, `SELECT id::text,version,body FROM knowledge_items WHERE org_id=$1::uuid AND id=ANY($2::uuid[]) AND status='published' AND (expires_at IS NULL OR expires_at>now()) ORDER BY id FOR SHARE`, orgID, idsToLock)
	if err != nil {
		return err
	}
	defer rows.Close()
	current := make(map[string]fact, len(facts))
	for rows.Next() {
		var item fact
		if err := rows.Scan(&item.ID, &item.Version, &item.Body); err != nil {
			return err
		}
		current[item.ID] = item
	}
	if err := rows.Err(); err != nil {
		return err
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
