package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/zyphrlabs/inquiry-agent/internal/inbox"
	"github.com/zyphrlabs/inquiry-agent/internal/integrations/email"
	"github.com/zyphrlabs/inquiry-agent/internal/integrations/messaging"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/clock"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

// Replies are sent in three steps so a customer is never messaged twice:
//
//  1. reserve: the reply is recorded as a 'queued' outbound message keyed by
//     the browser's client_request_id. A repeated request finds that row and
//     returns its outcome without calling the provider again.
//  2. send: the provider is called outside any transaction.
//  3. finish: the row is updated with the provider's outcome. If the process
//     stops between 2 and 3, inbox.ExpireStalledSends marks the row unknown so
//     a person reconciles it instead of anyone resending blindly.

type replyRequest struct {
	ClientRequestID    string   `json:"client_request_id"`
	Body               string   `json:"body"`
	Subject            string   `json:"subject"`
	DraftID            string   `json:"draft_id"`
	TemplateID         string   `json:"template_id"`
	TemplateParameters []string `json:"template_parameters"`
	AttachmentIDs      []string `json:"attachment_ids"`
}

// validate normalizes the request and returns a message for the user when it
// cannot be sent as given.
func (in *replyRequest) validate() string {
	in.Body = strings.TrimSpace(in.Body)
	in.Subject = strings.TrimSpace(in.Subject)
	switch {
	case ids.Validate(in.ClientRequestID) != nil:
		return "client_request_id must be a UUID generated once per reply"
	case in.TemplateID == "" && in.Body == "":
		return "reply body is required"
	case in.TemplateID != "" && (in.Body != "" || in.DraftID != ""):
		return "a WhatsApp template send cannot include free text or an assistant draft"
	case in.TemplateID != "" && len(in.AttachmentIDs) > 0:
		return "WhatsApp template replies cannot include email attachments"
	case in.TemplateID != "" && ids.Validate(in.TemplateID) != nil:
		return "invalid template id"
	case in.DraftID != "" && ids.Validate(in.DraftID) != nil:
		return "invalid assistant draft id"
	}
	return ""
}

// replyTarget is the conversation's channel account and the customer to answer.
type replyTarget struct {
	account, channel, provider, address     string
	displayName, accountReplyTo, accountBCC string
	conversationSubject, threadID           string
	contact, contactName                    string
	replyTo, listID, sourceMessageID        string
	providerMessageID, internetMessage      *string
	lastInboundAt                           *time.Time
	references                              []string
	settings                                []byte
}

// replyContent is what is recorded and sent.
type replyContent struct {
	subject, body, templateName string
	envelope                    inbox.ReplyEnvelope
	internetMessageID           string
}

func (s *Server) reply(w http.ResponseWriter, r *http.Request, org, id string) {
	var in replyRequest
	if !decodeRequest(w, r, &in, "invalid reply") {
		return
	}
	if problem := in.validate(); problem != "" {
		writeError(w, http.StatusBadRequest, problem)
		return
	}
	target, err := s.loadReplyTarget(r.Context(), org, id)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusConflict, "this conversation's channel is not connected; reconnect it in Channels to reply")
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if target.sourceMessageID == "" {
		writeError(w, http.StatusConflict, "this conversation has no inbound message to reply to")
		return
	}
	if target.channel == "website" {
		s.replyWebsite(w, r, org, id, in, target)
		return
	}
	if target.channel == "whatsapp" {
		s.replyWhatsApp(w, r, org, id, in, target)
		return
	}
	s.replyEmail(w, r, org, id, in, target)
}

func (s *Server) loadReplyTarget(ctx context.Context, org, conversationID string) (replyTarget, error) {
	t, err := s.replies.Target(ctx, org, conversationID)
	return replyTarget{
		account: t.AccountID, channel: t.Channel, provider: t.Provider, address: t.Address,
		displayName: t.DisplayName, accountReplyTo: t.AccountReplyTo, accountBCC: t.AccountBCC,
		conversationSubject: t.ConversationSubject, threadID: t.ThreadID,
		contact: t.Contact, contactName: t.ContactName,
		replyTo: t.ReplyTo, listID: t.ListID, sourceMessageID: t.SourceMessageID,
		providerMessageID: t.ProviderMessageID, internetMessage: t.InternetMessageID,
		lastInboundAt: t.LastInboundAt,
		references:    t.References, settings: t.Settings,
	}, err
}
func (s *Server) replyWhatsApp(w http.ResponseWriter, r *http.Request, org, conversationID string, in replyRequest, target replyTarget) {
	if len(in.AttachmentIDs) > 0 {
		writeError(w, http.StatusBadRequest, "attachments are available for email replies only")
		return
	}
	outbound := messaging.OutboundMessage{To: messaging.Contact{Address: target.contact}, Text: in.Body, ReplyToProviderMessageID: optional(target.providerMessageID)}
	content := replyContent{body: in.Body, envelope: inbox.ReplyEnvelope{
		FromAddress: target.address, FromName: target.displayName,
		To:        []inbox.ReplyMailbox{{Address: target.contact}},
		InReplyTo: optional(target.providerMessageID), ThreadID: target.threadID,
	}}
	if in.TemplateID != "" {
		template, problem, err := s.resolveTemplate(r.Context(), org, target.account, in)
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		if problem != "" {
			writeError(w, http.StatusBadRequest, problem)
			return
		}
		content = replyContent{body: templateReceipt(template, in.TemplateParameters), templateName: template.ProviderTemplateName,
			envelope: inbox.ReplyEnvelope{FromAddress: target.address, FromName: target.displayName,
				To:        []inbox.ReplyMailbox{{Address: target.contact}},
				InReplyTo: optional(target.providerMessageID), ThreadID: target.threadID,
				Metadata: inbox.MarshalEnvelopeMetadata(map[string]any{
					"template_id": template.ID, "template_parameters": in.TemplateParameters,
				}),
			}}
		outbound.Text = ""
		outbound.Template = &messaging.Template{Name: template.ProviderTemplateName, Language: template.Language, BodyParameters: in.TemplateParameters}
	}
	creds, err := s.whatsAppCredentials(r.Context(), target.account)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	adapter, err := messaging.ForProviderWithDeps(target.provider, messaging.Deps{Clock: clock.Real{}, Log: s.log})
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	sender, ok := adapter.(messaging.Sender)
	if !ok {
		writeError(w, http.StatusBadRequest, "provider cannot send")
		return
	}
	if s.checkReplyReplay(w, r, org, conversationID, in, content, target, nil) {
		return
	}
	if in.TemplateID == "" && !whatsAppServiceWindowOpen(target.lastInboundAt, time.Now().UTC()) {
		writeError(w, http.StatusConflict, "WhatsApp's 24-hour customer service window has closed. Select an approved template to reply.")
		return
	}

	messageID, reserved := s.reserveReply(w, r, org, conversationID, "whatsapp", target, in, content)
	if !reserved {
		return
	}
	res, sendErr := sender.Send(r.Context(), messaging.Account{ID: target.account, OrgID: org, Provider: target.provider, Address: target.address, Settings: json.RawMessage(target.settings)}, creds, outbound)
	state := res.State.String()
	if sendErr != nil && state != "unknown" {
		state = "failed"
	}
	if err := s.finishReply(r.Context(), org, conversationID, messageID, res.ProviderMessageID, state, res.Detail); err != nil {
		s.serverError(w, r, err)
		return
	}
	if state == "failed" || state == "rejected" {
		writeError(w, http.StatusBadGateway, "WhatsApp did not accept the reply")
		return
	}
	writeDeliveryOutcome(w, state, "")
}

func whatsAppServiceWindowOpen(lastInboundAt *time.Time, now time.Time) bool {
	return lastInboundAt != nil && !now.Before(*lastInboundAt) && now.Sub(*lastInboundAt) < 24*time.Hour
}

// resolveTemplate loads an approved template for the account and checks the
// variables against it. problem is a user-facing reason the send cannot go ahead.
func (s *Server) resolveTemplate(ctx context.Context, org, account string, in replyRequest) (savedTemplate, string, error) {
	var t savedTemplate
	err := s.q.QueryRow(ctx, `SELECT t.id::text,t.account_id::text,a.display_name,a.from_address::text,t.label,t.provider_template_name,t.language,t.body_parameter_count FROM message_templates t JOIN channel_accounts a ON a.id=t.account_id WHERE t.id=$1::uuid AND t.org_id=$2::uuid AND t.account_id=$3::uuid AND a.channel='whatsapp'`, in.TemplateID, org, account).
		Scan(&t.ID, &t.AccountID, &t.AccountName, &t.AccountAddress, &t.Label, &t.ProviderTemplateName, &t.Language, &t.BodyParameterCount)
	if errors.Is(err, pgx.ErrNoRows) {
		return savedTemplate{}, "template not found for this WhatsApp account", nil
	}
	if err != nil {
		return savedTemplate{}, "", err
	}
	if len(in.TemplateParameters) != t.BodyParameterCount {
		return savedTemplate{}, "template variable count does not match its saved definition", nil
	}
	for i := range in.TemplateParameters {
		in.TemplateParameters[i] = strings.TrimSpace(in.TemplateParameters[i])
		if in.TemplateParameters[i] == "" {
			return savedTemplate{}, "template variables cannot be empty", nil
		}
	}
	return t, "", nil
}

func (s *Server) replyEmail(w http.ResponseWriter, r *http.Request, org, conversationID string, in replyRequest, target replyTarget) {
	if in.TemplateID != "" {
		writeError(w, http.StatusBadRequest, "saved templates are only supported for WhatsApp")
		return
	}
	recipients, err := parseReplyMailboxes(target.contact)
	if err != nil || len(recipients) == 0 {
		writeError(w, http.StatusConflict, "the inbound email has no valid Reply-To recipient")
		return
	}
	replyTo, err := parseOptionalReplyMailbox(target.accountReplyTo)
	if err != nil {
		writeError(w, http.StatusConflict, "the email account Reply-To address is invalid")
		return
	}
	bcc, err := parseReplyMailboxes(target.accountBCC)
	if err != nil {
		writeError(w, http.StatusConflict, "the email account blind-copy address is invalid")
		return
	}
	content := replyContent{subject: replySubject(in.Subject, target.conversationSubject), body: in.Body,
		internetMessageID: inbox.NewInternetMessageID(target.address),
		envelope: inbox.ReplyEnvelope{FromAddress: target.address, FromName: target.displayName,
			To: recipients, Bcc: bcc, ReplyTo: replyTo, InReplyTo: optional(target.internetMessage),
			References: target.references, ListID: target.listID, ThreadID: target.threadID}}
	if s.checkReplyReplay(w, r, org, conversationID, in, content, target, in.AttachmentIDs) {
		return
	}
	var outboxStatus string
	if err := s.q.QueryRow(r.Context(), `SELECT outbox_status FROM channel_accounts WHERE id=$1::uuid AND org_id=$2::uuid AND channel='email'`, target.account, org).Scan(&outboxStatus); err != nil {
		s.serverError(w, r, err)
		return
	}
	if outboxStatus != "connected" {
		writeError(w, http.StatusConflict, "Link and verify an email outbox in Channels before sending replies")
		return
	}
	creds, err := s.emailCredentials(r.Context(), target.account)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	adapter, err := email.ForProviderWithDeps(target.provider, s.emailDeps)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	sender, ok := adapter.(email.Sender)
	if !ok {
		writeError(w, http.StatusBadRequest, "provider cannot send")
		return
	}
	staged, err := s.loadStagedEmailAttachments(r.Context(), org, conversationID, in.AttachmentIDs)
	if errors.Is(err, errInvalidAttachmentSelection) {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	messageID, reserved := s.reserveReply(w, r, org, conversationID, "email", target, in, content)
	if !reserved {
		s.releaseStagedEmailAttachments(r.Context(), in.AttachmentIDs)
		return
	}

	outbound := email.OutboundMessage{
		To: toEmailMailboxes(content.envelope.To), Cc: toEmailMailboxes(content.envelope.Cc), Bcc: toEmailMailboxes(content.envelope.Bcc),
		Subject: content.subject, TextBody: content.body, InternetMessageID: content.internetMessageID,
		InReplyTo: content.envelope.InReplyTo, References: content.envelope.References,
		ReplyToProviderThreadID: content.envelope.ThreadID, ReplyTo: toEmailMailbox(content.envelope.ReplyTo),
		FromName: target.displayName, ListIDsForThreading: content.envelope.ListID,
		AttachmentReader: s.attachmentReader(r.Context(), staged),
	}
	res, sendErr := sender.Send(r.Context(), email.Account{ID: target.account, OrgID: org, Provider: target.provider, Address: target.address, Settings: target.settings}, creds, outbound)
	state := res.State.String()
	if sendErr != nil && state != "unknown" {
		state = "failed"
	}
	if err := s.finishReply(r.Context(), org, conversationID, messageID, res.ProviderMessageID, state, res.Detail); err != nil {
		s.serverError(w, r, err)
		return
	}
	if state == "failed" || state == "rejected" {
		s.releaseStagedEmailAttachments(r.Context(), in.AttachmentIDs)
		writeError(w, http.StatusBadGateway, "email provider did not accept the reply")
		return
	}
	writeDeliveryOutcome(w, state, "")
}

func replySubject(requested, conversationSubject string) string {
	if requested != "" {
		return requested
	}
	if conversationSubject == "" || strings.HasPrefix(strings.ToLower(conversationSubject), "re:") {
		return conversationSubject
	}
	return "Re: " + conversationSubject
}

func parseReplyMailboxes(value string) ([]inbox.ReplyMailbox, error) {
	if strings.TrimSpace(value) == "" {
		return nil, nil
	}
	parsed, err := mail.ParseAddressList(strings.TrimSpace(value))
	if err != nil {
		return nil, err
	}
	mailboxes := make([]inbox.ReplyMailbox, 0, len(parsed))
	for _, mailbox := range parsed {
		if !strings.Contains(mailbox.Address, "@") {
			return nil, errors.New("reply mailbox has no domain")
		}
		mailboxes = append(mailboxes, inbox.ReplyMailbox{Address: mailbox.Address, DisplayName: mailbox.Name})
	}
	return mailboxes, nil
}

func parseOptionalReplyMailbox(value string) (*inbox.ReplyMailbox, error) {
	mailboxes, err := parseReplyMailboxes(value)
	if err != nil {
		return nil, err
	}
	if len(mailboxes) == 0 {
		return nil, nil
	}
	if len(mailboxes) != 1 {
		return nil, errors.New("outbound Reply-To must have one mailbox")
	}
	return &mailboxes[0], nil
}

func toEmailMailboxes(mailboxes []inbox.ReplyMailbox) []email.Mailbox {
	out := make([]email.Mailbox, 0, len(mailboxes))
	for _, mailbox := range mailboxes {
		out = append(out, email.Mailbox{Address: mailbox.Address, DisplayName: mailbox.DisplayName})
	}
	return out
}

func toEmailMailbox(mailbox *inbox.ReplyMailbox) *email.Mailbox {
	if mailbox == nil {
		return nil
	}
	return &email.Mailbox{Address: mailbox.Address, DisplayName: mailbox.DisplayName}
}

func (s *Server) attachmentReader(ctx context.Context, staged []stagedEmailAttachment) func(context.Context) ([]email.AttachmentSource, error) {
	if len(staged) == 0 {
		return nil
	}
	return func(context.Context) ([]email.AttachmentSource, error) {
		sources := make([]email.AttachmentSource, 0, len(staged))
		for _, attachment := range staged {
			key := attachment.StorageKey
			sources = append(sources, email.AttachmentSource{
				Filename: attachment.Filename, ContentType: attachment.ContentType, Size: attachment.SizeBytes,
				Open: func() (io.ReadCloser, error) { return s.files.Open(ctx, key) },
			})
		}
		return sources, nil
	}
}

func (s *Server) linkSentAttachments(ctx context.Context, org, conversationID, messageID string, attachmentIDs []string) error {
	return s.replies.LinkAttachments(ctx, org, conversationID, messageID, attachmentIDs)
}
func (s *Server) reserveReply(w http.ResponseWriter, r *http.Request, org, conversationID, channel string, target replyTarget, in replyRequest, content replyContent) (string, bool) {
	if channel == "email" && content.internetMessageID == "" {
		content.internetMessageID = inbox.NewInternetMessageID(target.address)
	}
	messageID, created, err := s.replies.Reserve(r.Context(), inbox.ReplyReservation{
		OrganizationID: org, ConversationID: conversationID, AccountID: target.account,
		Channel: channel, Subject: content.subject, Body: content.body,
		TemplateName: content.templateName, AIGenerated: in.DraftID != "", ClientRequestID: in.ClientRequestID,
		DraftID: in.DraftID, ReviewerID: principal(r).UserID, SourceMessageID: target.sourceMessageID,
		InternetMessageID: content.internetMessageID, AttachmentIDs: in.AttachmentIDs, Envelope: content.envelope,
	})
	if err != nil {
		if errors.Is(err, inbox.ErrReplyConflict) {
			writeError(w, http.StatusConflict, "this request id was already used for a different reply")
			return "", false
		}
		if errors.Is(err, inbox.ErrDraftUnavailable) || errors.Is(err, inbox.ErrDraftStale) || errors.Is(err, inbox.ErrReplyInFlight) || errors.Is(err, inbox.ErrOrganizationInactive) {
			writeError(w, http.StatusConflict, "assistant draft or conversation is no longer available for this reply")
			return "", false
		}
		s.serverError(w, r, err)
		return "", false
	}
	if !created {
		if !s.replayReply(w, r, org, conversationID, in.ClientRequestID) {
			writeError(w, http.StatusConflict, "this reply is already being sent")
		}
		return "", false
	}
	return messageID, true
}

func (s *Server) checkReplyReplay(w http.ResponseWriter, r *http.Request, org, conversationID string, in replyRequest, content replyContent, target replyTarget, attachmentIDs []string) bool {
	replay, found, err := s.replies.CheckReplay(r.Context(), inbox.ReplyReservation{
		OrganizationID: org, ConversationID: conversationID, AccountID: target.account,
		Channel: target.channel, Subject: content.subject, Body: content.body,
		TemplateName: content.templateName, AIGenerated: in.DraftID != "", ClientRequestID: in.ClientRequestID,
		DraftID: in.DraftID, SourceMessageID: target.sourceMessageID, AttachmentIDs: attachmentIDs,
		Envelope: content.envelope,
	})
	if errors.Is(err, inbox.ErrReplyConflict) {
		writeError(w, http.StatusConflict, "this request id was already used for a different reply")
		return true
	}
	if err != nil {
		s.serverError(w, r, err)
		return true
	}
	if !found {
		return false
	}
	s.writeRecordedReply(w, replay, conversationID)
	return true
}

func (s *Server) replayReply(w http.ResponseWriter, r *http.Request, org, conversationID, clientRequestID string) bool {
	reply, found, err := s.replies.Find(r.Context(), org, clientRequestID)
	if err != nil {
		s.serverError(w, r, err)
		return true
	}
	if !found {
		return false
	}
	s.writeRecordedReply(w, reply, conversationID)
	return true
}

func (s *Server) writeRecordedReply(w http.ResponseWriter, reply inbox.RecordedReply, conversationID string) {
	switch {
	case reply.ConversationID != conversationID:
		writeError(w, http.StatusConflict, "this request id was already used for a different conversation")
	case reply.State == "queued":
		warning := "this reply is already being sent; refresh the conversation in a moment"
		writeJSON(w, http.StatusAccepted, deliveryResponse{State: reply.State, Warning: &warning})
	case reply.State == "failed":
		writeError(w, http.StatusConflict, "this reply already failed to send; send it again as a new reply")
	default:
		writeDeliveryOutcome(w, reply.State, "")
	}
}
func (s *Server) finishReply(ctx context.Context, org, conversationID, messageID, providerMessageID, state, detail string) error {
	return s.replies.Finish(ctx, org, conversationID, messageID, providerMessageID, state, detail)
}
func writeDeliveryOutcome(w http.ResponseWriter, state, warning string) {
	if state == "unknown" && warning == "" {
		warning = "delivery state is unknown; reconcile before retrying"
	}
	if warning != "" {
		writeJSON(w, http.StatusAccepted, deliveryResponse{State: state, Warning: &warning})
		return
	}
	writeJSON(w, http.StatusOK, deliveryResponse{State: state})
}

func templateReceipt(template savedTemplate, parameters []string) string {
	var body strings.Builder
	fmt.Fprintf(&body, "Template: %s (%s)", template.Label, template.Language)
	for i, parameter := range parameters {
		fmt.Fprintf(&body, "\n%d. %s", i+1, parameter)
	}
	return body.String()
}

// A website reply is published to the visitor API in the same transaction as
// its reservation. Submitted means available locally; it does not claim read.
func (s *Server) replyWebsite(w http.ResponseWriter, r *http.Request, org, conversationID string, in replyRequest, target replyTarget) {
	if in.Subject != "" || in.TemplateID != "" || len(in.TemplateParameters) > 0 || len(in.AttachmentIDs) > 0 {
		writeError(w, http.StatusBadRequest, "website replies support text and an optional assistant draft only")
		return
	}
	if len(in.Body) > 16*1024 {
		writeError(w, http.StatusBadRequest, "website reply must be at most 16 KiB")
		return
	}
	reply, err := s.replies.PublishWebsite(r.Context(), inbox.ReplyReservation{
		OrganizationID: org, ConversationID: conversationID, AccountID: target.account,
		Channel: "website", Body: in.Body, AIGenerated: in.DraftID != "", ClientRequestID: in.ClientRequestID,
		DraftID: in.DraftID, ReviewerID: principal(r).UserID, SourceMessageID: target.sourceMessageID,
		Envelope: inbox.ReplyEnvelope{FromAddress: target.address, FromName: target.displayName,
			To: []inbox.ReplyMailbox{{Address: target.contact}}, ThreadID: target.threadID},
	})
	if err != nil {
		if errors.Is(err, inbox.ErrReplyConflict) || errors.Is(err, inbox.ErrDraftUnavailable) || errors.Is(err, inbox.ErrDraftStale) || errors.Is(err, inbox.ErrReplyInFlight) || errors.Is(err, inbox.ErrOrganizationInactive) {
			writeError(w, http.StatusConflict, "this reply conflicts with an existing request or the conversation has changed")
			return
		}
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, deliveryResponse{State: reply.State})
}
