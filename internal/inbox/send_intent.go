package inbox

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/mail"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/zyphrlabs/inquiry-agent/internal/integrations/messaging"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

var (
	ErrDraftUnavailable     = errors.New("inbox: assistant draft is no longer available")
	ErrDraftStale           = errors.New("inbox: assistant draft was generated for an older inbound message")
	ErrReplyConflict        = errors.New("inbox: reply request id is already bound to a different payload")
	ErrReplyInFlight        = errors.New("inbox: assistant draft already has a send in progress")
	ErrOrganizationInactive = errors.New("inbox: organization is not active for outbound sends")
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
	status, autoState, channel, sourceMessageID, body, autoRequestID string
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
		var activeOutbound bool
		err = tx.QueryRow(ctx, `SELECT EXISTS(
			SELECT 1 FROM messages WHERE org_id=$1::uuid AND conversation_id=$2::uuid
			  AND source_message_id=$3::uuid AND direction='outbound'
			  AND (delivery_status IN ('queued','unknown') OR (channel<>'website' AND delivery_status='submitted'))
		)`, in.OrganizationID, in.ConversationID, in.SourceMessageID).Scan(&activeOutbound)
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
			result, updateErr := tx.Exec(ctx, `UPDATE drafts SET auto_reply_state='sending',sent_message_id=$2::uuid,body_text=$3,content_hash=$4 WHERE id=$1::uuid AND org_id=$5::uuid AND conversation_id=$6::uuid AND status='proposed' AND auto_reply_state='queued'`, in.DraftID, messageID, in.Body, contentHash(in.Body), in.OrganizationID, in.ConversationID)
			if updateErr != nil {
				return "", false, fmt.Errorf("inbox: claim automatic reply draft: %w", updateErr)
			}
			if result.RowsAffected() != 1 {
				return "", false, ErrDraftUnavailable
			}
		} else {
			autoState := locked.draft.autoState
			if autoState == "queued" {
				autoState = "skipped"
			}
			source := "agent"
			if locked.draft.body != in.Body || locked.draft.autoState == "queued" {
				source = "agent_edited_by_human"
			}
			result, updateErr := tx.Exec(ctx, `UPDATE drafts SET status='approved',source=$3,body_text=$4,content_hash=$5,reviewed_by=NULLIF($6,'')::uuid,reviewed_at=now(),sent_message_id=$2::uuid,auto_reply_state=$7 WHERE id=$1::uuid AND org_id=$8::uuid AND conversation_id=$9::uuid AND status IN ('proposed','edited') AND auto_reply_state NOT IN ('sending','sent','unknown')`, in.DraftID, messageID, source, in.Body, contentHash(in.Body), in.ReviewerID, autoState, in.OrganizationID, in.ConversationID)
			if updateErr != nil {
				return "", false, fmt.Errorf("inbox: approve and claim reply draft: %w", updateErr)
			}
			if result.RowsAffected() != 1 {
				return "", false, ErrDraftUnavailable
			}
		}
	}
	if !automatic {
		if _, updateErr := tx.Exec(ctx, `UPDATE drafts SET status='cancelled',auto_reply_state='skipped',
			rejection_reason='superseded by a manual reply'
			WHERE org_id=$1::uuid AND conversation_id=$2::uuid AND source_message_id=$3::uuid
			  AND auto_reply_state='queued' AND ($4::text='' OR id<>NULLIF($4::text,'')::uuid)`,
			in.OrganizationID, in.ConversationID, in.SourceMessageID, in.DraftID); updateErr != nil {
			return "", false, fmt.Errorf("inbox: cancel queued automatic replies superseded by manual reply: %w", updateErr)
		}
	}
	if len(in.AttachmentIDs) != 0 {
		result, updateErr := tx.Exec(ctx, `UPDATE message_attachments SET message_id=$4::uuid,status='stored',expires_at=NULL WHERE id=ANY($1::uuid[]) AND org_id=$2::uuid AND conversation_id=$3::uuid AND message_id IS NULL AND status IN ('staged','sending') AND expires_at>now()`, in.AttachmentIDs, in.OrganizationID, in.ConversationID, messageID)
		if updateErr != nil {
			return "", false, fmt.Errorf("inbox: link outbound reply attachments: %w", updateErr)
		}
		if result.RowsAffected() != int64(len(in.AttachmentIDs)) {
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
	var messageID, conversationID, accountID, channel, sourceMessageID string
	var storedHash []byte
	var headers []byte
	var state string
	err := tx.QueryRow(ctx, `SELECT id::text,conversation_id::text,account_id::text,channel,
		COALESCE(source_message_id::text,''),delivery_status,send_intent_hash,headers
		FROM messages WHERE org_id=$1::uuid AND client_request_id=$2::uuid`, in.OrganizationID, in.ClientRequestID).
		Scan(&messageID, &conversationID, &accountID, &channel, &sourceMessageID, &state, &storedHash, &headers)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", false, nil
	}
	if err != nil {
		return "", "", false, err
	}
	candidate := in
	candidate.AccountID = accountID
	candidate.Channel = channel
	candidate.SourceMessageID = sourceMessageID
	if len(headers) != 0 {
		var saved struct {
			SendMetadata struct {
				SendEnvelope json.RawMessage `json:"send_envelope"`
			} `json:"send_metadata"`
		}
		if err := json.Unmarshal(headers, &saved); err == nil && len(saved.SendMetadata.SendEnvelope) != 0 {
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
	if conversationID != in.ConversationID || len(storedHash) != len(intentHash) || !bytes.Equal(storedHash, intentHash[:]) {
		return "", state, true, ErrReplyConflict
	}
	return messageID, state, true, nil
}

func (c *ReplyCoordinator) lockReplyContext(ctx context.Context, tx db.Querier, orgID, conversationID, draftID string) (lockedReplyContext, error) {
	var lockedID string
	if err := tx.QueryRow(ctx, `SELECT id::text FROM conversations WHERE id=$1::uuid AND org_id=$2::uuid FOR UPDATE`, conversationID, orgID).Scan(&lockedID); err != nil {
		return lockedReplyContext{}, err
	}
	var out lockedReplyContext
	if draftID != "" {
		draft := &lockedDraft{}
		err := tx.QueryRow(ctx, `SELECT status,auto_reply_state,channel,COALESCE(source_message_id::text,''),body_text,COALESCE(auto_request_id::text,'') FROM drafts WHERE id=$1::uuid AND org_id=$2::uuid AND conversation_id=$3::uuid FOR UPDATE`, draftID, orgID, conversationID).Scan(&draft.status, &draft.autoState, &draft.channel, &draft.sourceMessageID, &draft.body, &draft.autoRequestID)
		if errors.Is(err, pgx.ErrNoRows) {
			return lockedReplyContext{}, ErrDraftUnavailable
		}
		if err != nil {
			return lockedReplyContext{}, err
		}
		out.draft = draft
	}
	var organizationStatus string
	if err := tx.QueryRow(ctx, `SELECT status FROM organizations WHERE id=$1::uuid FOR SHARE`, orgID).Scan(&organizationStatus); err != nil {
		return lockedReplyContext{}, err
	}
	if organizationStatus != "active" {
		return lockedReplyContext{}, ErrOrganizationInactive
	}
	err := tx.QueryRow(ctx, `SELECT id::text FROM messages WHERE conversation_id=$1::uuid AND org_id=$2::uuid AND direction='inbound' ORDER BY received_at DESC,created_at DESC,id DESC LIMIT 1`, conversationID, orgID).Scan(&out.latestInboundID)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return lockedReplyContext{}, err
	}
	return out, nil
}

func insertReplyIntent(ctx context.Context, tx db.Querier, in ReplyReservation, intentHash [32]byte) (string, error) {
	var to, cc []string
	var err error
	if in.Channel == "email" {
		to, err = mailboxAddresses(in.Envelope.To)
		if err != nil {
			return "", err
		}
		cc, err = mailboxAddresses(in.Envelope.Cc)
		if err != nil {
			return "", err
		}
		if _, err = mailboxAddresses(in.Envelope.Bcc); err != nil {
			return "", err
		}
	} else if in.Channel == "website" {
		to, err = websiteAddresses(in.Envelope.To)
		if err != nil {
			return "", err
		}
	} else {
		to, err = messagingAddresses(in.Envelope.To)
		if err != nil {
			return "", err
		}
	}
	if to == nil {
		to = []string{}
	}
	if cc == nil {
		cc = []string{}
	}
	references := in.Envelope.References
	if references == nil {
		references = []string{}
	}
	headers := map[string]any{}
	if in.Envelope.ReplyTo != nil {
		headers["Reply-To"] = formatMailbox(*in.Envelope.ReplyTo)
	}
	if listID := strings.TrimSpace(in.Envelope.ListID); listID != "" {
		headers["List-Id"] = listID
	}
	metadata := map[string]any{}
	if len(in.Envelope.Metadata) != 0 {
		var decoded any
		if err := json.Unmarshal(in.Envelope.Metadata, &decoded); err != nil {
			return "", fmt.Errorf("inbox: invalid reply envelope metadata: %w", err)
		}
		if fields, ok := decoded.(map[string]any); ok {
			metadata = fields
		} else {
			metadata["value"] = decoded
		}
	}
	if len(in.Envelope.Bcc) > 0 {
		metadata["bcc"] = in.Envelope.Bcc
	}
	metadata["send_envelope"] = in.Envelope
	if in.Envelope.ThreadID != "" {
		metadata["provider_thread_id"] = in.Envelope.ThreadID
	}
	if len(metadata) > 0 {
		headers["send_metadata"] = metadata
	}
	var headersJSON []byte
	if len(headers) != 0 {
		headersJSON, err = json.Marshal(headers)
		if err != nil {
			return "", err
		}
	} else {
		headersJSON = []byte(`{}`)
	}
	var sourceDraftID any
	if in.DraftID != "" {
		sourceDraftID = in.DraftID
	}
	var sourceMessageID any
	if in.SourceMessageID != "" {
		sourceMessageID = in.SourceMessageID
	}
	returnID := ""
	err = tx.QueryRow(ctx, `INSERT INTO messages(
		org_id,conversation_id,account_id,direction,channel,from_addr,from_name,to_addrs,cc_addrs,
		subject,body_text,template_name,ai_generated,delivery_status,reconcile_required,sent_at,
		client_request_id,send_intent_hash,source_draft_id,source_message_id,internet_message_id,
		in_reply_to,thread_references,headers)
		VALUES($1::uuid,$2::uuid,$3::uuid,'outbound',$4,NULLIF($5,'')::citext,$6,$7::citext[],$8::citext[],
		$9,$10,NULLIF($11,''),$12,'queued',false,now(),$13::uuid,$14,$15::uuid,$16::uuid,NULLIF($17,''),
		NULLIF($18,''),$19::text[],$20::jsonb)
		ON CONFLICT (org_id,client_request_id) WHERE client_request_id IS NOT NULL DO NOTHING
		RETURNING id::text`, in.OrganizationID, in.ConversationID, in.AccountID, in.Channel,
		in.Envelope.FromAddress, in.Envelope.FromName, to, cc, in.Subject, in.Body,
		in.TemplateName, in.AIGenerated, in.ClientRequestID, intentHash[:], sourceDraftID,
		sourceMessageID, in.InternetMessageID, in.Envelope.InReplyTo, references, headersJSON).Scan(&returnID)
	if err != nil {
		return "", err
	}
	return returnID, nil
}

func hashReplyIntent(in ReplyReservation) ([32]byte, error) {
	in.AttachmentIDs = normalizeAttachmentIDs(in.AttachmentIDs)
	envelope, err := normalizeReplyEnvelope(in.Channel, in.Envelope)
	if err != nil {
		return [32]byte{}, err
	}
	// Message-ID is generated by the server after the reservation starts. It is
	// intentionally excluded so a retry with the same request ID is stable.
	intent := struct {
		OrganizationID, ConversationID, AccountID, Channel          string
		SourceDraftID, SourceMessageID, Subject, Body, TemplateName string
		AIGenerated                                                 bool
		Envelope                                                    ReplyEnvelope
		AttachmentIDs                                               []string
	}{in.OrganizationID, in.ConversationID, in.AccountID, in.Channel, in.DraftID, in.SourceMessageID, in.Subject, in.Body, in.TemplateName, in.AIGenerated, envelope, in.AttachmentIDs}
	encoded, err := json.Marshal(intent)
	if err != nil {
		return [32]byte{}, err
	}
	return sha256.Sum256(encoded), nil
}

func normalizeReplyEnvelope(channel string, envelope ReplyEnvelope) (ReplyEnvelope, error) {
	envelope.FromAddress = strings.TrimSpace(envelope.FromAddress)
	envelope.FromName = strings.TrimSpace(envelope.FromName)
	envelope.InReplyTo = strings.TrimSpace(envelope.InReplyTo)
	envelope.ListID = strings.TrimSpace(envelope.ListID)
	envelope.ThreadID = strings.TrimSpace(envelope.ThreadID)
	if channel == "email" {
		from, err := canonicalMailbox(ReplyMailbox{Address: envelope.FromAddress})
		if err != nil {
			return ReplyEnvelope{}, err
		}
		envelope.FromAddress = from.Address
	} else if channel == "website" {
		if !websiteAccountAddress(envelope.FromAddress) {
			return ReplyEnvelope{}, errors.New("inbox: invalid website sender")
		}
	} else if envelope.FromAddress != "" {
		phone := messaging.NormalizeNumberIdentity(envelope.FromAddress)
		if phone == "" {
			return ReplyEnvelope{}, errors.New("inbox: invalid messaging sender")
		}
		envelope.FromAddress = phone
	}
	var err error
	if envelope.To, err = normalizeMailboxes(channel, envelope.To); err != nil {
		return ReplyEnvelope{}, err
	}
	if envelope.Cc, err = normalizeMailboxes(channel, envelope.Cc); err != nil {
		return ReplyEnvelope{}, err
	}
	if envelope.Bcc, err = normalizeMailboxes(channel, envelope.Bcc); err != nil {
		return ReplyEnvelope{}, err
	}
	if envelope.ReplyTo != nil {
		if channel == "email" {
			mailbox, err := canonicalMailbox(*envelope.ReplyTo)
			if err != nil {
				return ReplyEnvelope{}, err
			}
			envelope.ReplyTo = &mailbox
		} else {
			envelope.ReplyTo.Address = strings.TrimSpace(envelope.ReplyTo.Address)
			envelope.ReplyTo.DisplayName = strings.TrimSpace(envelope.ReplyTo.DisplayName)
			if channel == "website" && envelope.ReplyTo.Address != "" && !websiteVisitorAddress(envelope.ReplyTo.Address) {
				return ReplyEnvelope{}, errors.New("inbox: invalid website reply-to")
			}
		}
		if envelope.ReplyTo.Address == "" {
			envelope.ReplyTo = nil
		}
	}
	refs := make([]string, 0, len(envelope.References))
	for _, ref := range envelope.References {
		if ref = strings.TrimSpace(ref); ref != "" {
			refs = append(refs, ref)
		}
	}
	envelope.References = refs
	if len(envelope.References) == 0 {
		envelope.References = nil
	}
	if len(envelope.Metadata) != 0 {
		var value any
		if err := json.Unmarshal(envelope.Metadata, &value); err != nil {
			return ReplyEnvelope{}, fmt.Errorf("inbox: invalid reply envelope metadata: %w", err)
		}
		normalized, err := json.Marshal(value)
		if err != nil {
			return ReplyEnvelope{}, err
		}
		if string(normalized) == "{}" || string(normalized) == "null" {
			envelope.Metadata = nil
		} else {
			envelope.Metadata = normalized
		}
	} else {
		envelope.Metadata = nil
	}
	return envelope, nil
}

func websiteAccountAddress(address string) bool {
	return strings.HasPrefix(address, "website-") && ids.Validate(strings.TrimPrefix(address, "website-")) == nil
}

func websiteVisitorAddress(address string) bool {
	return strings.HasPrefix(address, "visitor:") && ids.Validate(strings.TrimPrefix(address, "visitor:")) == nil
}

func websiteAddresses(mailboxes []ReplyMailbox) ([]string, error) {
	if len(mailboxes) == 0 {
		return nil, nil
	}
	out := make([]string, 0, len(mailboxes))
	for _, mailbox := range mailboxes {
		address := strings.TrimSpace(mailbox.Address)
		if !websiteVisitorAddress(address) {
			return nil, errors.New("inbox: invalid website recipient")
		}
		out = append(out, address)
	}
	sort.Strings(out)
	return out, nil
}

func normalizeMailboxes(channel string, mailboxes []ReplyMailbox) ([]ReplyMailbox, error) {
	if len(mailboxes) == 0 {
		return nil, nil
	}
	out := make([]ReplyMailbox, 0, len(mailboxes))
	for _, mailbox := range mailboxes {
		if channel == "email" {
			canonical, err := canonicalMailbox(mailbox)
			if err != nil {
				return nil, err
			}
			out = append(out, canonical)
		} else if channel == "website" {
			mailbox.Address = strings.TrimSpace(mailbox.Address)
			mailbox.DisplayName = strings.TrimSpace(mailbox.DisplayName)
			if !websiteVisitorAddress(mailbox.Address) {
				return nil, errors.New("inbox: invalid website recipient")
			}
			out = append(out, mailbox)
		} else {
			phone := messaging.NormalizeNumberIdentity(mailbox.Address)
			if phone == "" {
				return nil, errors.New("inbox: invalid messaging recipient")
			}
			mailbox.Address = phone
			mailbox.DisplayName = strings.TrimSpace(mailbox.DisplayName)
			out = append(out, mailbox)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		left := strings.ToLower(out[i].Address) + "\x00" + strings.ToLower(out[i].DisplayName)
		right := strings.ToLower(out[j].Address) + "\x00" + strings.ToLower(out[j].DisplayName)
		return left < right
	})
	return out, nil
}

func canonicalMailbox(mailbox ReplyMailbox) (ReplyMailbox, error) {
	parsed, err := mail.ParseAddress(formatMailbox(mailbox))
	if err != nil || !strings.Contains(parsed.Address, "@") {
		return ReplyMailbox{}, errors.New("inbox: invalid reply mailbox")
	}
	return ReplyMailbox{Address: strings.ToLower(strings.TrimSpace(parsed.Address)), DisplayName: strings.TrimSpace(parsed.Name)}, nil
}

func normalizeAttachmentIDs(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.ToLower(strings.TrimSpace(value))
		if value != "" {
			out = append(out, value)
		}
	}
	sort.Strings(out)
	unique := out[:0]
	for _, value := range out {
		if len(unique) == 0 || unique[len(unique)-1] != value {
			unique = append(unique, value)
		}
	}
	return unique
}

func mailboxAddresses(mailboxes []ReplyMailbox) ([]string, error) {
	addresses := make([]string, 0, len(mailboxes))
	for _, mailbox := range mailboxes {
		parsed, err := mail.ParseAddress(formatMailbox(mailbox))
		if err != nil || !strings.Contains(parsed.Address, "@") {
			return nil, errors.New("inbox: invalid reply mailbox")
		}
		addresses = append(addresses, parsed.Address)
	}
	return addresses, nil
}

func messagingAddresses(mailboxes []ReplyMailbox) ([]string, error) {
	addresses := make([]string, 0, len(mailboxes))
	for _, mailbox := range mailboxes {
		address := messaging.NormalizeNumberIdentity(mailbox.Address)
		if address == "" {
			return nil, errors.New("inbox: invalid messaging recipient")
		}
		addresses = append(addresses, address)
	}
	return addresses, nil
}

func formatMailbox(mailbox ReplyMailbox) string {
	if strings.TrimSpace(mailbox.DisplayName) == "" {
		return strings.TrimSpace(mailbox.Address)
	}
	return (&mail.Address{Name: mailbox.DisplayName, Address: mailbox.Address}).String()
}

func contentHash(body string) string {
	digest := sha256.Sum256([]byte(body))
	return fmt.Sprintf("%x", digest[:])
}

func newInternetMessageID(fromAddress string) string {
	address, err := mail.ParseAddress(fromAddress)
	domain := "inquiry-agent.local"
	if err == nil {
		if _, candidate, ok := strings.Cut(address.Address, "@"); ok && strings.TrimSpace(candidate) != "" {
			domain = candidate
		}
	}
	return "reply-" + ids.New() + "@" + domain
}

// NewInternetMessageID returns a stable RFC 5322 identifier to persist before
// a provider call. A caller must reuse the same value for that reservation.
func NewInternetMessageID(fromAddress string) string { return newInternetMessageID(fromAddress) }
