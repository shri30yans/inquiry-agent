package whatsappcloud

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/integrations/messaging"
)

// signaturePrefix is the algorithm label Meta puts on the digest header:
// "X-Hub-Signature-256: sha256=<hex>". The prefix frames the digest rather than
// being part of it, so it is stripped before comparison and a delivery without it
// is refused instead of guessed about.
const signaturePrefix = "sha256="

// objectWhatsAppBusinessAccount is the payload discriminator Meta sends on every
// WhatsApp webhook delivery.
const objectWhatsAppBusinessAccount = "whatsapp_business_account"

// The change field and the event types. The Type values are what
// provider_events.event_type stores, so they belong to the platform's vocabulary
// rather than this package's.
const (
	fieldMessages        = "messages"
	eventMessageReceived = "message.received"
	eventMessageStatus   = "message.status"
)

// VerifySignature implements messaging.WebhookVerifier.
//
// The comparison runs over the bytes the caller received, which is why the
// contract takes a []byte rather than a decoded value: JSON that has been
// unmarshaled and re-encoded does not hash to the same digest, so a handler that
// decodes first and verifies second rejects every genuine delivery.
func (a *Adapter) VerifySignature(body []byte, signatureHeader string, appSecret string) error {
	if strings.TrimSpace(appSecret) == "" {
		return errors.New("whatsappcloud: no application secret is configured, so webhook deliveries cannot be verified")
	}
	if int64(len(body)) > a.deps.Limits.MaxWebhookBodyBytes {
		return fmt.Errorf("whatsappcloud: webhook body is %d bytes, over the %d byte ceiling",
			len(body), a.deps.Limits.MaxWebhookBodyBytes)
	}
	if len(body) == 0 {
		return errors.New("whatsappcloud: webhook delivery has an empty body")
	}
	digest, err := parseSignatureHeader(signatureHeader)
	if err != nil {
		return err
	}
	mac := hmac.New(sha256.New, []byte(appSecret))
	mac.Write(body)
	if !hmac.Equal(digest, mac.Sum(nil)) {
		return errors.New("whatsappcloud: webhook signature does not match the request body")
	}
	return nil
}

// parseSignatureHeader extracts the raw digest from a header value.
func parseSignatureHeader(header string) ([]byte, error) {
	if strings.TrimSpace(header) == "" {
		return nil, errors.New("whatsappcloud: webhook delivery has no signature header")
	}
	if !strings.HasPrefix(header, signaturePrefix) {
		return nil, fmt.Errorf("whatsappcloud: webhook signature must be prefixed with %q; a different algorithm means "+
			"the subscription is not the one this adapter verifies", signaturePrefix)
	}
	digest, err := hex.DecodeString(strings.TrimPrefix(header, signaturePrefix))
	if err != nil {
		return nil, fmt.Errorf("whatsappcloud: webhook signature is not hexadecimal: %w", err)
	}
	if len(digest) != sha256.Size {
		return nil, fmt.Errorf("whatsappcloud: webhook signature is %d bytes, want %d", len(digest), sha256.Size)
	}
	return digest, nil
}

// VerifyChallenge implements messaging.WebhookVerifier, answering Meta's
// subscription handshake.
//
// configuredToken is the token configured for this webhook endpoint. Meta's
// subscription handshake is app-wide, so the API injects this value from its
// secret configuration rather than selecting a channel account from the request.
// An empty value refuses rather than accepting a challenge without comparison.
func (a *Adapter) VerifyChallenge(mode string, challenge string, verifyToken string, configuredToken string) (string, error) {
	if strings.TrimSpace(configuredToken) == "" {
		return "", problem(messaging.ProblemUnsupported,
			"no webhook verify token is configured, so the subscription handshake cannot be completed",
			errors.New("whatsappcloud: configured verify token is empty"))
	}
	if mode != "subscribe" {
		return "", problem(messaging.ProblemUnsupported,
			fmt.Sprintf("webhook handshake mode %q is not \"subscribe\"", mode), nil)
	}
	if subtle.ConstantTimeCompare([]byte(verifyToken), []byte(configuredToken)) != 1 {
		return "", problem(messaging.ProblemCredentials,
			"the verify token in the handshake does not match the configured token", nil)
	}
	if challenge == "" {
		return "", problem(messaging.ProblemUnsupported, "webhook handshake carried no challenge to echo", nil)
	}
	return challenge, nil
}

// webhookPayload is Meta's delivery envelope.
//
// The message and status items stay as raw JSON until they are needed, because the
// caller stores the unmodified provider payload in provider_events. A struct that
// dropped the fields this adapter does not read yet would make that stored copy
// lossy.
type webhookPayload struct {
	Object string         `json:"object"`
	Entry  []webhookEntry `json:"entry"`
}

type webhookEntry struct {
	// ID is the WhatsApp Business Account id, kept as an account key so the caller
	// can attribute a delivery to a channel_accounts row.
	ID      string          `json:"id"`
	Changes []webhookChange `json:"changes"`
}

type webhookChange struct {
	Field string          `json:"field"`
	Value json.RawMessage `json:"value"`
}

type webhookValue struct {
	MessagingProduct string            `json:"messaging_product"`
	Metadata         webhookMetadata   `json:"metadata"`
	Contacts         []webhookContact  `json:"contacts"`
	Messages         []json.RawMessage `json:"messages"`
	Statuses         []json.RawMessage `json:"statuses"`
}

type webhookMetadata struct {
	DisplayPhoneNumber string `json:"display_phone_number"`
	PhoneNumberID      string `json:"phone_number_id"`
}

type webhookContact struct {
	Profile struct {
		Name string `json:"name"`
	} `json:"profile"`
	WaID string `json:"wa_id"`
}

type webhookMessage struct {
	From      string `json:"from"`
	ID        string `json:"id"`
	Timestamp string `json:"timestamp"`
	Type      string `json:"type"`

	Text *struct {
		Body string `json:"body"`
	} `json:"text"`

	Image    *webhookMedia `json:"image"`
	Video    *webhookMedia `json:"video"`
	Audio    *webhookMedia `json:"audio"`
	Document *webhookMedia `json:"document"`
	Sticker  *webhookMedia `json:"sticker"`

	// Context names the message this one quotes, which is how a customer's reply to
	// an agent's message is recognized.
	Context *struct {
		ID string `json:"id"`
	} `json:"context"`

	Metadata *webhookMessageMetadata `json:"metadata"`

	Errors []webhookError `json:"errors"`

	// Reaction keeps a payload that describes another message rather than a new
	// enquiry, so it can be ignored explicitly instead of stored as an empty
	// message.
	Reaction json.RawMessage `json:"reaction"`
}

// webhookMessageMetadata is the per-message block. Only the fields the platform
// acts on are named: the raw payload the caller stores in provider_events keeps
// everything else, including the conversation origin and the display number.
type webhookMessageMetadata struct {
	PhoneNumberID string `json:"phone_number_id"`
	Conversation  *struct {
		ID string `json:"id"`
	} `json:"conversation"`
}

type webhookMedia struct {
	ID       string `json:"id"`
	MimeType string `json:"mime_type"`
	SHA256   string `json:"sha256"`
	Filename string `json:"filename"`
	Caption  string `json:"caption"`
	// FileSize is what the provider reported. It is advice, not a guarantee, so the
	// download path enforces its own ceiling.
	FileSize flexInt `json:"file_size"`
}

type webhookStatus struct {
	ID          string         `json:"id"`
	RecipientID string         `json:"recipient_id"`
	Status      string         `json:"status"`
	Timestamp   string         `json:"timestamp"`
	Errors      []webhookError `json:"errors"`
}

type webhookError struct {
	Code    int    `json:"code"`
	Title   string `json:"title"`
	Message string `json:"message"`
}

// DecodeWebhook implements messaging.WebhookVerifier.
//
// The caller MUST have passed the body to VerifySignature first: this function
// interprets content it cannot authenticate. It performs no I/O and stores nothing.
//
// One undecodable item does not abort the batch. A customer message the adapter
// cannot read is counted in WebhookBatch.Ignored, described in Note, and still
// leaves its raw payload behind in provider_events for a later interpreter,
// rather than silently losing the original event.
func (a *Adapter) DecodeWebhook(_ context.Context, body []byte) (messaging.WebhookBatch, error) {
	if int64(len(body)) > a.deps.Limits.MaxWebhookBodyBytes {
		return messaging.WebhookBatch{}, fmt.Errorf("whatsappcloud: webhook body is %d bytes, over the %d byte ceiling",
			len(body), a.deps.Limits.MaxWebhookBodyBytes)
	}
	var payload webhookPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		return messaging.WebhookBatch{}, fmt.Errorf("whatsappcloud: decode webhook: %w", err)
	}
	if payload.Object != objectWhatsAppBusinessAccount {
		return messaging.WebhookBatch{}, fmt.Errorf("whatsappcloud: webhook payload is for object %q, not %q: this subscription is not a WhatsApp delivery",
			payload.Object, objectWhatsAppBusinessAccount)
	}

	batch := messaging.WebhookBatch{}
	seenAccount := map[string]bool{}
	seenDelivery := map[string]bool{}
	notes := map[string]bool{}
	ignore := func(note string) {
		batch.Ignored++
		notes[note] = true
	}
	add := func(event messaging.WebhookEvent) {
		if seenDelivery[event.DeliveryID] {
			ignore("duplicate event id inside one delivery: " + event.DeliveryID)
			return
		}
		seenDelivery[event.DeliveryID] = true
		if event.Message != nil && event.Message.ParseNote != "" {
			notes[event.Message.ParseNote] = true
		}
		batch.Events = append(batch.Events, event)
	}

	for _, entry := range payload.Entry {
		if entry.ID != "" && !seenAccount[entry.ID] {
			seenAccount[entry.ID] = true
			batch.AccountKeys = append(batch.AccountKeys, entry.ID)
		}
		for _, change := range entry.Changes {
			if change.Field != fieldMessages {
				ignore(fmt.Sprintf("change field %q is not message activity", change.Field))
				continue
			}
			var value webhookValue
			if err := json.Unmarshal(change.Value, &value); err != nil {
				ignore("a change value could not be parsed")
				continue
			}
			if value.MessagingProduct != messagingProduct {
				ignore(fmt.Sprintf("a change is for messaging_product %q", value.MessagingProduct))
				continue
			}
			if value.Metadata.PhoneNumberID != "" && !seenAccount[value.Metadata.PhoneNumberID] {
				seenAccount[value.Metadata.PhoneNumberID] = true
				batch.AccountKeys = append(batch.AccountKeys, value.Metadata.PhoneNumberID)
			}
			names := contactNames(value.Contacts)
			for _, raw := range value.Messages {
				if event, ok := a.messageEvent(raw, names, value.Metadata.PhoneNumberID, ignore); ok {
					add(event)
				}
			}
			for _, raw := range value.Statuses {
				if event, ok := a.statusEvent(raw, value.Metadata.PhoneNumberID, ignore); ok {
					add(event)
				}
			}
		}
	}
	sort.Strings(batch.AccountKeys)
	batch.Note = joinNotes(notes)
	return batch, nil
}

// messageEvent turns one raw message item into an inbound event. ok is false when
// the item cannot become one, which the ignore callback has already described: a
// customer message dropped here is a lost enquiry, so every drop is reported.
func (a *Adapter) messageEvent(raw json.RawMessage, names map[string]string, accountKey string, ignore func(string)) (messaging.WebhookEvent, bool) {
	var msg webhookMessage
	if err := json.Unmarshal(raw, &msg); err != nil {
		ignore("an inbound message item could not be parsed")
		return messaging.WebhookEvent{}, false
	}
	if strings.TrimSpace(msg.ID) == "" {
		ignore("an inbound message carried no id, so it cannot be deduplicated")
		return messaging.WebhookEvent{}, false
	}
	if msg.Reaction != nil {
		// A reaction describes another message and is not an enquiry. The contract
		// has no event for it yet, so it is recorded as ignored rather than stored
		// as an empty message.
		ignore("a reaction payload is not interpreted")
		return messaging.WebhookEvent{}, false
	}

	in := messaging.InboundMessage{
		ProviderMessageID: msg.ID,
		Kind:              mapKind(msg.Type),
		From: messaging.Contact{
			ProviderID:  msg.From,
			Address:     messaging.NormalizeNumberIdentity(msg.From),
			DisplayName: names[msg.From],
		},
		To: messaging.Contact{ProviderID: accountKey},
	}
	if msg.Context != nil {
		in.ReplyToProviderMessageID = msg.Context.ID
	}
	if msg.Text != nil {
		in.Text = msg.Text.Body
	}
	if media := firstMedia(&msg); media != nil {
		in.Media = media
		if in.Text == "" {
			in.Text = media.Caption
		}
	}
	if msg.Metadata != nil {
		if msg.Metadata.Conversation != nil {
			in.ConversationID = msg.Metadata.Conversation.ID
		}
		if in.To.ProviderID == "" {
			in.To.ProviderID = msg.Metadata.PhoneNumberID
		}
	}
	// A WhatsApp thread is the customer's number even when the payload carries no
	// conversation object, so threading does not depend on a field Meta has moved
	// between API versions.
	if in.ConversationID == "" && in.From.ProviderID != "" {
		in.ConversationID = "wa_id:" + in.From.ProviderID
	}

	in.Timestamp, in.ParseNote = a.messageTime(msg.Timestamp)
	if len(msg.Errors) > 0 {
		in.ParseNote = appendNote(in.ParseNote, "the provider reported an error on this inbound message: "+
			msg.Errors[0].Title)
	}
	if in.Kind == messaging.MessageUnknown {
		in.ParseNote = appendNote(in.ParseNote, fmt.Sprintf(
			"payload type %q is not interpreted by this build; the raw payload is retained", msg.Type))
	}
	if in.Text == "" && in.Media == nil && in.Kind != messaging.MessageInteractive {
		in.ParseNote = appendNote(in.ParseNote, "the payload carried no text and no media")
	}

	return messaging.WebhookEvent{
		AccountKey: accountKey,
		// The provider gives no per-delivery identifier, so provider_events' dedupe
		// key is the message id plus what happened to it: a redelivery of the same
		// inbound message collapses, while that message and its statuses stay
		// distinct events.
		DeliveryID: msg.ID + ":received",
		Type:       eventMessageReceived,
		Message:    &in,
		Payload:    raw,
	}, true
}

// statusEvent turns one raw status item into a delivery-change event.
func (a *Adapter) statusEvent(raw json.RawMessage, accountKey string, ignore func(string)) (messaging.WebhookEvent, bool) {
	var st webhookStatus
	if err := json.Unmarshal(raw, &st); err != nil {
		ignore("a status change could not be parsed")
		return messaging.WebhookEvent{}, false
	}
	if strings.TrimSpace(st.ID) == "" {
		ignore("a status carried no message id, so it cannot be matched to a send")
		return messaging.WebhookEvent{}, false
	}
	status := mapDeliveryStatus(st.Status)
	detail := ""
	code := 0
	title := ""
	if len(st.Errors) > 0 {
		code = st.Errors[0].Code
		title = st.Errors[0].Title
		detail = redact(truncateOneLine(st.Errors[0].Message, 300))
		if status == messaging.StatusOther {
			// An error answer with a status word this build does not know is still a
			// failure; the code and detail say what kind.
			status = messaging.StatusFailed
		}
	}
	return messaging.WebhookEvent{
		AccountKey: accountKey,
		// The status word is part of the key so sent, delivered and read for one
		// message stay three events instead of one that overwrites two.
		DeliveryID: st.ID + ":" + st.Status,
		Type:       eventMessageStatus,
		Status: &messaging.StatusUpdate{
			ProviderMessageID:  st.ID,
			Status:             status,
			Recipient:          messaging.Contact{ProviderID: st.RecipientID, Address: messaging.NormalizeNumberIdentity(st.RecipientID)},
			Timestamp:          a.timeOrNow(st.Timestamp),
			ProviderErrorCode:  code,
			ProviderErrorTitle: title,
			Detail:             detail,
		},
		Payload: raw,
	}, true
}

// DecodeStatusPayload applies the same interpretation to a previously stored
// individual status object that DecodeWebhook applies at receipt time. The
// persisted payload has already passed signature verification; this method only
// interprets it and performs no I/O.
func (a *Adapter) DecodeStatusPayload(raw json.RawMessage) (messaging.StatusUpdate, error) {
	var note string
	event, ok := a.statusEvent(raw, "", func(message string) { note = message })
	if !ok || event.Status == nil {
		if note == "" {
			note = "status payload could not be interpreted"
		}
		return messaging.StatusUpdate{}, fmt.Errorf("whatsappcloud: replay stored status: %s", note)
	}
	return *event.Status, nil
}

// mapDeliveryStatus maps the provider's status word onto the contract, keeping an
// unrecognized answer as StatusOther rather than inventing a state the delivery
// column cannot hold.
func mapDeliveryStatus(raw string) messaging.DeliveryStatus {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "sent":
		return messaging.StatusSent
	case "delivered":
		return messaging.StatusDelivered
	case "read":
		return messaging.StatusRead
	case "failed", "undelivered":
		return messaging.StatusFailed
	case "":
		return messaging.StatusOther
	default:
		return messaging.StatusOther
	}
}

// mapKind maps the provider's payload type onto the contract's message kinds.
func mapKind(raw string) messaging.MessageKind {
	trimmed := strings.ToLower(strings.TrimSpace(raw))
	kind := messaging.MediaKind(trimmed)
	if kind.Valid() {
		return messaging.MessageKind(kind)
	}
	switch trimmed {
	case "text":
		return messaging.MessageText
	case "interactive", "button", "list", "form":
		return messaging.MessageInteractive
	case "location", "live_location":
		return messaging.MessageLocation
	default:
		return messaging.MessageUnknown
	}
}

// firstMedia returns the attachment a message carries, or nil.
func firstMedia(msg *webhookMessage) *messaging.MediaRef {
	candidates := []struct {
		kind  messaging.MediaKind
		media *webhookMedia
	}{
		{messaging.MediaImage, msg.Image},
		{messaging.MediaVideo, msg.Video},
		{messaging.MediaAudio, msg.Audio},
		{messaging.MediaDocument, msg.Document},
		{messaging.MediaSticker, msg.Sticker},
	}
	for _, c := range candidates {
		if c.media == nil {
			continue
		}
		return &messaging.MediaRef{
			Kind:      c.kind,
			ID:        c.media.ID,
			MimeType:  c.media.MimeType,
			Filename:  c.media.Filename,
			SHA256:    c.media.SHA256,
			Caption:   c.media.Caption,
			SizeBytes: c.media.FileSize.bytes(),
		}
	}
	return nil
}

// contactNames indexes the address-book entries of a delivery by wa_id, which is
// where the customer's display name lives: the message item carries only the
// number.
func contactNames(contacts []webhookContact) map[string]string {
	names := make(map[string]string, len(contacts))
	for _, c := range contacts {
		if c.WaID != "" {
			names[c.WaID] = c.Profile.Name
		}
	}
	return names
}

// messageTime parses the provider's seconds-since-epoch string. A missing or
// unparseable timestamp falls back to the wired clock and says so in the note,
// because a message with no time is still a message the customer sent.
func (a *Adapter) messageTime(raw string) (time.Time, string) {
	ts := strings.TrimSpace(raw)
	if ts == "" {
		return a.deps.Clock.Now().UTC(), "the provider sent no timestamp, so arrival time was used"
	}
	sec, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return a.deps.Clock.Now().UTC(), fmt.Sprintf("the provider timestamp %q is not a unix time, so arrival time was used",
			truncateOneLine(ts, 20))
	}
	return time.Unix(sec, 0).UTC(), ""
}

// timeOrNow is messageTime without the note channel, for statuses.
func (a *Adapter) timeOrNow(raw string) time.Time {
	sec, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil {
		return a.deps.Clock.Now().UTC()
	}
	return time.Unix(sec, 0).UTC()
}

func appendNote(existing, addition string) string {
	if existing == "" {
		return addition
	}
	return existing + "; " + addition
}

func joinNotes(notes map[string]bool) string {
	if len(notes) == 0 {
		return ""
	}
	list := make([]string, 0, len(notes))
	for note := range notes {
		list = append(list, note)
	}
	sort.Strings(list)
	return strings.Join(list, "; ")
}
