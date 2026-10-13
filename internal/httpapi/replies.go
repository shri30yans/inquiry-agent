package httpapi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/zyphrlabs/inquiry-agent/internal/integrations/email"
	"github.com/zyphrlabs/inquiry-agent/internal/integrations/messaging"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/clock"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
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
	account, channel, provider, address string
	conversationSubject, threadID       string
	contact, contactName                string
	providerMessageID, internetMessage  *string
	references                          []string
	settings                            []byte
}

// replyContent is what is recorded and sent.
type replyContent struct {
	subject, body, templateName string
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
	if replayed := s.replayReply(w, r, org, id, in.ClientRequestID); replayed {
		return
	}
	if in.DraftID != "" {
		var available bool
		err := s.q.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM drafts WHERE id=$1::uuid AND org_id=$2::uuid AND conversation_id=$3::uuid AND status IN ('proposed','edited'))`, in.DraftID, org, id).Scan(&available)
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		if !available {
			writeError(w, http.StatusConflict, "assistant draft is no longer available")
			return
		}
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
	if target.channel == "whatsapp" {
		s.replyWhatsApp(w, r, org, id, in, target)
		return
	}
	s.replyEmail(w, r, org, id, in, target)
}

func (s *Server) loadReplyTarget(ctx context.Context, org, conversationID string) (replyTarget, error) {
	var t replyTarget
	err := s.q.QueryRow(ctx, `SELECT c.account_id::text,c.channel,a.provider,a.from_address::text,c.subject,COALESCE(c.provider_thread_id,''),COALESCE(m.from_addr::text,m.to_addrs[1]::text,''),COALESCE(m.from_name,''),m.provider_message_id,m.internet_message_id,m.thread_references,a.settings FROM conversations c JOIN channel_accounts a ON a.id=c.account_id LEFT JOIN LATERAL(SELECT from_addr,to_addrs,from_name,provider_message_id,internet_message_id,thread_references FROM messages WHERE conversation_id=c.id AND direction='inbound' ORDER BY sent_at DESC LIMIT 1)m ON true WHERE c.id=$1::uuid AND c.org_id=$2::uuid AND a.status='active'`, conversationID, org).
		Scan(&t.account, &t.channel, &t.provider, &t.address, &t.conversationSubject, &t.threadID, &t.contact, &t.contactName, &t.providerMessageID, &t.internetMessage, &t.references, &t.settings)
	return t, err
}

func (s *Server) replyWhatsApp(w http.ResponseWriter, r *http.Request, org, conversationID string, in replyRequest, target replyTarget) {
	if len(in.AttachmentIDs) > 0 {
		writeError(w, http.StatusBadRequest, "attachments are available for email replies only")
		return
	}
	outbound := messaging.OutboundMessage{To: messaging.Contact{Address: target.contact}, Text: in.Body, ReplyToProviderMessageID: optional(target.providerMessageID)}
	content := replyContent{body: in.Body}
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
		content = replyContent{body: templateReceipt(template, in.TemplateParameters), templateName: template.ProviderTemplateName}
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
	s.finishDraft(r.Context(), in.DraftID, messageID, in.Body, org, state)
	writeDeliveryOutcome(w, state, "")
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
	subject := replySubject(in.Subject, target.conversationSubject)
	staged, err := s.loadStagedEmailAttachments(r.Context(), org, conversationID, in.AttachmentIDs)
	if errors.Is(err, errInvalidAttachmentSelection) {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	messageID, reserved := s.reserveReply(w, r, org, conversationID, "email", target, in, replyContent{subject: subject, body: in.Body})
	if !reserved {
		s.releaseStagedEmailAttachments(r.Context(), in.AttachmentIDs)
		return
	}

	outbound := email.OutboundMessage{
		To: []email.Mailbox{{Address: target.contact, DisplayName: target.contactName}}, Subject: subject, TextBody: in.Body,
		InReplyTo: optional(target.internetMessage), References: target.references, ReplyToProviderThreadID: target.threadID,
		AttachmentReader: s.attachmentReader(r.Context(), staged),
	}
	res, sendErr := sender.Send(r.Context(), email.Account{ID: target.account, OrgID: org, Provider: target.provider, Address: target.address, Settings: target.settings}, creds, outbound)
	state := res.State.String()
	// Without a provider message id an unknown outcome cannot be reconciled,
	// so it is treated as a failure the person can safely send again.
	if sendErr != nil && (state != "unknown" || res.ProviderMessageID == "") {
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
	warning := ""
	if err := s.linkSentAttachments(r.Context(), org, conversationID, messageID, in.AttachmentIDs); err != nil {
		s.logError(r.Context(), "sent email attachment could not be linked to its message", "conversation_id", conversationID, "message_id", messageID, "error", err)
		warning = "email was submitted, but its attachment records could not be linked; contact a workspace admin before retrying"
	}
	s.finishDraft(r.Context(), in.DraftID, messageID, in.Body, org, state)
	writeDeliveryOutcome(w, state, warning)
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
	if len(attachmentIDs) == 0 {
		return nil
	}
	return s.tx.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		result, err := tx.Exec(ctx, `UPDATE message_attachments SET message_id=$4::uuid,status='stored',expires_at=NULL WHERE id=ANY($1::uuid[]) AND org_id=$2::uuid AND conversation_id=$3::uuid AND message_id IS NULL AND status='sending' AND expires_at>now()`, attachmentIDs, org, conversationID, messageID)
		if err != nil {
			return err
		}
		if result.RowsAffected() != int64(len(attachmentIDs)) {
			return errInvalidAttachmentSelection
		}
		return nil
	})
}

// reserveReply records the reply as queued before the provider is called. It
// returns false after writing a response when the request id was already used.
func (s *Server) reserveReply(w http.ResponseWriter, r *http.Request, org, conversationID, channel string, target replyTarget, in replyRequest, content replyContent) (string, bool) {
	var messageID string
	err := s.q.QueryRow(r.Context(), `INSERT INTO messages(org_id,conversation_id,account_id,direction,channel,subject,body_text,template_name,delivery_status,reconcile_required,sent_at,client_request_id) VALUES($1::uuid,$2::uuid,$3::uuid,'outbound',$4,$5,$6,NULLIF($7,''),'queued',false,now(),$8::uuid) ON CONFLICT (org_id,client_request_id) WHERE client_request_id IS NOT NULL DO NOTHING RETURNING id::text`,
		org, conversationID, target.account, channel, content.subject, content.body, content.templateName, in.ClientRequestID).Scan(&messageID)
	if errors.Is(err, pgx.ErrNoRows) {
		// A concurrent duplicate won the race between replayReply and here.
		if !s.replayReply(w, r, org, conversationID, in.ClientRequestID) {
			writeError(w, http.StatusConflict, "this reply is already being sent")
		}
		return "", false
	}
	if err != nil {
		s.serverError(w, r, err)
		return "", false
	}
	return messageID, true
}

// replayReply answers a repeated request with the original outcome. It returns
// true when a response was written.
func (s *Server) replayReply(w http.ResponseWriter, r *http.Request, org, conversationID, clientRequestID string) bool {
	var recordedConversation, state string
	err := s.q.QueryRow(r.Context(), `SELECT conversation_id::text,delivery_status FROM messages WHERE org_id=$1::uuid AND client_request_id=$2::uuid`, org, clientRequestID).Scan(&recordedConversation, &state)
	if errors.Is(err, pgx.ErrNoRows) {
		return false
	}
	if err != nil {
		s.serverError(w, r, err)
		return true
	}
	switch {
	case recordedConversation != conversationID:
		writeError(w, http.StatusConflict, "this request id was already used for a different conversation")
	case state == "queued":
		warning := "this reply is already being sent; refresh the conversation in a moment"
		writeJSON(w, http.StatusAccepted, deliveryResponse{State: state, Warning: &warning})
	case state == "failed":
		writeError(w, http.StatusConflict, "this reply already failed to send; send it again as a new reply")
	default:
		writeDeliveryOutcome(w, state, "")
	}
	return true
}

// finishReply stores the provider's outcome on the reserved message and, for a
// reply that left, updates the conversation in the same transaction.
func (s *Server) finishReply(ctx context.Context, org, conversationID, messageID, providerMessageID, state, detail string) error {
	if state != "accepted_by_provider" && state != "submitted" && state != "unknown" {
		state = "failed"
	}
	return s.tx.Tx(context.WithoutCancel(ctx), func(ctx context.Context, tx db.Querier) error {
		if _, err := tx.Exec(ctx, `UPDATE messages SET provider_message_id=NULLIF($3,''),delivery_status=$4,delivery_detail=NULLIF($5,''),reconcile_required=$6,sent_at=now() WHERE id=$1::uuid AND org_id=$2::uuid AND delivery_status='queued'`,
			messageID, org, providerMessageID, state, detail, state == "unknown"); err != nil {
			return fmt.Errorf("record reply outcome: %w", err)
		}
		if state == "failed" {
			return nil
		}
		_, err := tx.Exec(ctx, `UPDATE conversations SET message_count=message_count+1,last_message_at=GREATEST(COALESCE(last_message_at,now()),now()),unread_count=0 WHERE id=$1::uuid AND org_id=$2::uuid`, conversationID, org)
		return err
	})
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

func (s *Server) finishDraft(ctx context.Context, draftID, messageID, body, org, state string) {
	if draftID == "" || messageID == "" {
		return
	}
	hash := sha256.Sum256([]byte(body))
	contentHash := hex.EncodeToString(hash[:])
	if state == "accepted_by_provider" || state == "submitted" {
		result, err := s.q.Exec(ctx, `UPDATE drafts SET status='sent',body_text=$3,content_hash=$4,sent_message_id=$2::uuid,reviewed_at=now() WHERE id=$1::uuid AND org_id=$5::uuid`, draftID, messageID, body, contentHash, org)
		if err != nil || result.RowsAffected() != 1 {
			s.logError(ctx, "sent assistant draft could not be finalized", "draft_id", draftID, "message_id", messageID, "error", err)
		}
	} else if state == "unknown" {
		result, err := s.q.Exec(ctx, `UPDATE drafts SET status='cancelled',rejection_reason='delivery state unknown; reconcile before retry',sent_message_id=$2::uuid WHERE id=$1::uuid AND org_id=$3::uuid`, draftID, messageID, org)
		if err != nil || result.RowsAffected() != 1 {
			s.logError(ctx, "uncertain assistant draft could not be finalized", "draft_id", draftID, "message_id", messageID, "error", err)
		}
	}
}
