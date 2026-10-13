// Package messaging owns the provider-neutral contract for connected chat
// channels: what a provider can do (Capabilities), how an inbound message
// arrives (WebhookVerifier, MessageSink, StatusSink), how an outbound message
// leaves (Sender) and how a media attachment is retrieved (MediaFetcher).
//
// Ownership: vocabulary and invariants. This package holds no HTTP code, no SQL
// and no credentials. Protocol adapters live in subpackages (whatsappcloud
// today) and register themselves in registry.go's capability matrix so the rest
// of the system can ask "does this account need polling?" and get the truth.
//
// Three rules carry over from email and shape every type here:
//
//   - The adapter never persists anything. Inbound messages and delivery
//     statuses are handed to sinks so the caller stores the message, the
//     customer, the thread and the provider event in one transaction it owns.
//     Attachment bodies arrive as an io.ReadCloser the caller closes and stores.
//   - Delivery claims are honest. SendState reports what the provider actually
//     answered, and anything it did not confirm is Unknown, which forces
//     reconciliation instead of a retry that messages the customer twice.
//   - Channel settings belong to the adapter. The neutral Account carries
//     channel_accounts.settings as raw JSON: a WhatsApp phone number id and
//     another provider's settings have no fields in common, and inventing a
//     union struct would only hide which adapter owns which key.
package messaging

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/clock"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/observability"
)

// ChannelWhatsApp is the channel value stored in channel_accounts.channel for
// every provider in this package. The CHECK constraint in
// migrations/0003_channel_accounts.sql lists it beside 'email'.
const ChannelWhatsApp = "whatsapp"

// Provider names as stored in channel_accounts.provider. This list and the
// database CHECK constraint must agree; registry.go is the single place that
// maps a name to its adapter and capabilities.
const (
	// ProviderWhatsAppCloud is Meta's WhatsApp Business Platform Cloud API:
	// graph.facebook.com for sends, one webhook subscription for inbound.
	ProviderWhatsAppCloud = "whatsapp_cloud"
)

// Capabilities reports what one provider can do, persisted as JSON in
// channel_accounts.capabilities and read by humans.
//
// A provider that cannot do something must report false: the scheduler decides
// whether to poll an account from Push, so a fabricated true silently strands
// the channel.
type Capabilities struct {
	// Push means the provider notifies this application when a message arrives,
	// so the scheduler never polls. For WhatsApp this is the webhook
	// subscription; there is no read-the-inbox-later API to fall back on.
	Push bool `json:"push"`
	// DeliveryReceipts means the provider reports delivered and read events for
	// messages this application sent, which is what makes the delivered and read
	// values of messages.delivery_status reachable rather than aspirational.
	DeliveryReceipts bool `json:"delivery_receipts"`
	// ReadReceipts means the provider reports that the recipient opened the
	// message. No email protocol does this reliably; WhatsApp does.
	ReadReceipts bool `json:"read_receipts"`
	// Templates means the provider requires and supports pre-approved message
	// templates. Business-initiated WhatsApp conversations cannot be started
	// with free text at all, so a bot that lacks templates can only ever reply.
	Templates bool `json:"templates"`
	// Media means the adapter can receive and send attachments.
	Media bool `json:"media"`
}

// Provider is the identity and connection surface of one channel account.
//
// Implementations must be safe for concurrent use: one adapter instance serves
// every account of that provider.
type Provider interface {
	// Channel returns the channel_accounts.channel value, "whatsapp".
	Channel() string
	// Provider returns the channel_accounts.provider value, e.g.
	// "whatsapp_cloud".
	Provider() string
	// Capabilities reports what this provider can do: a static property of the
	// adapter, answerable before any credential exists.
	Capabilities() Capabilities
	// TestConnection verifies that the account's settings and stored credentials
	// work. Credentials resolve through Deps.Credentials.
	//
	// The returned error, if any, is actionable and secret-free: provider error
	// text passes through secrets.Redact before it reaches a caller.
	TestConnection(ctx context.Context, acct Account) error
}

// ConnectionTester verifies an account whose credentials the caller has already
// opened. Provider.TestConnection is the settings-only form the UI uses; this is
// the form the worker uses when it just decrypted a token.
type ConnectionTester interface {
	TestConnectionWithCredentials(ctx context.Context, acct Account, creds Credentials) error
}

// WebhookVerifier authenticates and interprets a provider delivery. It is a
// separate interface because only the HTTP-facing process needs it, and because
// the secrets it verifies against are passed per call rather than read from the
// environment by the adapter.
type WebhookVerifier interface {
	// VerifySignature proves that body is byte-identical to what the provider
	// signed. signatureHeader is the raw header value, including its algorithm
	// prefix. appSecret is the provider application secret.
	//
	// The caller MUST pass the unmodified request bytes. Re-marshaled JSON does
	// not hash to the same value, so a handler that decodes first and verifies
	// afterwards rejects every legitimate delivery.
	VerifySignature(body []byte, signatureHeader string, appSecret string) error

	// VerifyChallenge answers the provider's one-time subscription handshake. It
	// returns the challenge to echo back when mode and verifyToken match what
	// the operator configured for this account, and a ConnectionError naming the
	// mismatch otherwise.
	VerifyChallenge(mode string, challenge string, verifyToken string, configuredToken string) (string, error)

	// DecodeWebhook turns a body that VerifySignature already accepted into
	// provider events. It performs no network I/O and persists nothing: the
	// caller stores the raw payload in provider_events and then delivers each
	// event to its sinks.
	DecodeWebhook(ctx context.Context, body []byte) (WebhookBatch, error)
}

// Account is one connected sending number. It carries no secret material: the
// access token arrives separately in Credentials, decrypted by the caller.
type Account struct {
	ID       string
	OrgID    string
	Provider string
	// Address is the channel address as channel_accounts.from_address stores it:
	// E.164 with the leading plus, "+919876543210".
	Address     string
	DisplayName string
	// Settings is the raw channel_accounts.settings payload, decoded and
	// normalized by the adapter that owns its keys.
	Settings json.RawMessage
}

// Credentials holds opened (plaintext-in-memory) secrets for one account.
//
// The values in channel_credentials are `enc:v1:` ciphertext opened by the
// caller with secrets.Registry, which is why this package never sees a Registry
// and never re-encrypts anything. Credentials must not be logged; use
// RedactedString() in any log attribute.
type Credentials struct {
	// AccessToken authorizes Graph API calls for this business phone number. It
	// is a long-lived system-user token; a 24-hour test-token expiry is an
	// operational problem, not a type this package can represent.
	AccessToken string
	// WebhookVerifyToken is the shared secret Meta echoes back during the
	// subscription handshake (channel credential key
	// whatsapp_webhook_verify_token).
	WebhookVerifyToken string
}

// RedactedString describes which fields are populated without revealing them.
// Safe as a log attribute.
func (c Credentials) RedactedString() string {
	parts := make([]string, 0, 2)
	if c.AccessToken != "" {
		parts = append(parts, "access_token=set")
	}
	if c.WebhookVerifyToken != "" {
		parts = append(parts, "webhook_verify_token=set")
	}
	if len(parts) == 0 {
		return "credentials(empty)"
	}
	return "credentials(" + strings.Join(parts, " ") + ")"
}

// Contact is one participant of a conversation.
//
// Address is the normalized E.164 form and ProviderID is the provider's own
// identifier for the same party (a WhatsApp wa_id: digits, no plus). Both are
// kept because customer_identities can key on 'phone' or on 'provider_id', and
// dropping either would make a later re-normalization impossible.
type Contact struct {
	Address     string
	ProviderID  string
	DisplayName string
}

// Identity returns the most specific identifier available for matching, which is
// the normalized address when the adapter produced one.
func (c Contact) Identity() string {
	if c.Address != "" {
		return c.Address
	}
	return c.ProviderID
}

// MediaKind is the type of an attachment. It is a closed set because the
// provider's payload uses these names and the platform branches on them.
type MediaKind string

const (
	MediaImage    MediaKind = "image"
	MediaVideo    MediaKind = "video"
	MediaAudio    MediaKind = "audio"
	MediaDocument MediaKind = "document"
	MediaSticker  MediaKind = "sticker"
)

// Valid reports whether k is one of the kinds the contract defines.
func (k MediaKind) Valid() bool {
	switch k {
	case MediaImage, MediaVideo, MediaAudio, MediaDocument, MediaSticker:
		return true
	default:
		return false
	}
}

// MediaRef describes an attachment without its bytes.
//
// Exactly one of Link and ID is set on an outbound message: Link points at a
// publicly reachable URL the provider fetches, ID names media already uploaded
// to the provider. An inbound message always carries ID, and Link is empty
// because the provider's download URL is short-lived and must be re-minted
// through MediaFetcher rather than stored.
type MediaRef struct {
	Kind      MediaKind
	Link      string
	ID        string
	Filename  string
	MimeType  string
	SizeBytes int64
	// Caption is the customer's own text attached to a media payload. Inbound
	// messages carry it here rather than in InboundMessage.Text, so a photo with a
	// question written on it is not stored as an empty message.
	Caption string
	// SHA256 is the digest the provider reported, which lets a caller prove that a
	// download it stored is the file the provider sent.
	SHA256 string
}

// Template is a pre-approved message template. Business-initiated WhatsApp
// conversations must use one, so this type carries what the provider matches
// against: the approved name, the language variant, and the variables that fill
// its placeholders.
type Template struct {
	Name     string
	Language string
	// BodyParameters fills the template's positional variables, in order. A
	// count that does not match the approved template is a provider rejection,
	// not something this platform can validate.
	BodyParameters []string
	// Header is the media attached to the template's header component, or nil
	// when the header is fixed text or absent.
	Header *MediaRef
}

// OutboundMessage is one message to send through an account.
//
// Exactly one of Text, Media and Template is the payload. Media and Template
// are separate fields rather than a kind tag because a reply carries a body and
// a template never does, and a caller should not be able to build a message that
// the provider can only guess at.
type OutboundMessage struct {
	To Contact

	Text  string
	Media *MediaRef
	// Template is a pre-approved message, required to start a conversation the
	// customer did not open.
	Template *Template

	// ReplyToProviderMessageID is the wamid of the inbound message being
	// answered. WhatsApp shows the quoted message above the reply; without it a
	// reply is indistinguishable from a new message to the customer.
	ReplyToProviderMessageID string

	// PreviewURL asks the provider to render a link preview for Text. Only
	// meaningful when Text is the payload.
	PreviewURL bool
}

// SendState is what the provider actually confirmed about one send.
type SendState int

const (
	// SendStateUnknown means the transport could not tell whether the provider
	// accepted the message: the connection died after the request body was
	// written, or the deadline expired while the response was pending. The
	// caller MUST reconcile (wait for the delivery webhook, or look the wamid up)
	// before retrying, or the customer gets the message twice. It is the zero
	// value on purpose: a forgotten assignment cannot look like success.
	SendStateUnknown SendState = iota
	// SendStateAcceptedByProvider means the provider returned the id it assigned
	// to the message. That is acceptance for delivery, not delivery: the sent,
	// delivered and read answers arrive later as StatusUpdates.
	SendStateAcceptedByProvider
	// SendStateRejected means the provider refused the message and it definitely
	// was not accepted. ProviderErrorCode carries the reason.
	SendStateRejected
)

// String implements fmt.Stringer for logs.
func (s SendState) String() string {
	switch s {
	case SendStateUnknown:
		return "unknown"
	case SendStateAcceptedByProvider:
		return "accepted_by_provider"
	case SendStateRejected:
		return "rejected"
	default:
		return fmt.Sprintf("send_state(%d)", int(s))
	}
}

// SendResult reports the outcome of one send attempt.
type SendResult struct {
	State SendState
	// ProviderMessageID is the wamid the provider assigned. It is returned even
	// when the state is Unknown, because a send that timed out may still produce
	// a webhook carrying this id, which is what makes reconciliation possible.
	ProviderMessageID string
	// ProviderErrorCode is the provider's numeric error code (0 when the request
	// was never refused). It is stored in messages.provider_error_code.
	ProviderErrorCode int
	// Detail is a short, secret-free explanation. Never a message body, never a
	// token.
	Detail string
	// Recipient is the address the provider resolved the send to, which differs
	// from what the caller typed whenever the provider normalizes an input.
	Recipient Contact
}

// DeliveryStatus mirrors the delivery answers a chat provider reports, and maps
// onto the messages.delivery_status CHECK in migrations/0005_inbox.sql.
type DeliveryStatus string

const (
	// StatusSent: the provider accepted the message. Stored as
	// 'accepted_by_provider'.
	StatusSent DeliveryStatus = "sent"
	// StatusDelivered: it reached the recipient's device.
	StatusDelivered DeliveryStatus = "delivered"
	// StatusRead: the recipient opened it.
	StatusRead DeliveryStatus = "read"
	// StatusFailed: the provider gave up. Errors carry the reason.
	StatusFailed DeliveryStatus = "failed"
	// StatusOther: a provider status this contract does not model yet (played,
	// acknowledged, deleted). Recorded, never guessed at.
	StatusOther DeliveryStatus = "other"
)

// DeliveryStatusColumn returns the messages.delivery_status value for this
// status, or the empty string when the provider's answer has no column value
// yet. The caller must not invent one: an unmodelled status is a fact to store
// in delivery_detail, not a state to map onto.
func (s DeliveryStatus) DeliveryStatusColumn() string {
	switch s {
	case StatusSent:
		return "accepted_by_provider"
	case StatusDelivered:
		return "delivered"
	case StatusRead:
		return "read"
	case StatusFailed:
		return "failed"
	default:
		return ""
	}
}

// StatusUpdate is one delivery answer for a message this application sent.
type StatusUpdate struct {
	// ProviderMessageID is the wamid the status refers to, matching
	// messages.provider_message_id.
	ProviderMessageID string
	Recipient         Contact
	Status            DeliveryStatus
	Timestamp         time.Time
	// ProviderErrorCode and ProviderErrorTitle are set when Status is
	// StatusFailed. The code is what distinguishes a retryable rate limit from a
	// permanent invalid-number refusal.
	ProviderErrorCode  int
	ProviderErrorTitle string
	Detail             string
}

// MessageKind classifies an inbound payload. It is the provider's own type name,
// kept verbatim so an unrecognized future kind becomes MessageUnknown rather
// than a parse error that drops the customer's message.
type MessageKind string

const (
	MessageText        MessageKind = "text"
	MessageImage       MessageKind = "image"
	MessageVideo       MessageKind = "video"
	MessageAudio       MessageKind = "audio"
	MessageDocument    MessageKind = "document"
	MessageSticker     MessageKind = "sticker"
	MessageInteractive MessageKind = "interactive"
	MessageLocation    MessageKind = "location"
	MessageUnknown     MessageKind = "unknown"
)

// InboundMessage is one parsed customer message as the platform needs to see it.
type InboundMessage struct {
	// ProviderMessageID is the wamid: the provider's identifier for this message.
	// It is the dedupe key, so provider_events and messages both key on it.
	ProviderMessageID string
	// ConversationID is the provider's thread identifier. WhatsApp names the
	// thread directly, which is what conversations.provider_thread_id stores.
	ConversationID string

	Kind MessageKind
	From Contact
	To   Contact

	Timestamp time.Time
	Text      string
	Media     *MediaRef

	// ReplyToProviderMessageID is the wamid the customer quoted, when their
	// message is a reply to one of ours.
	ReplyToProviderMessageID string

	// ParseNote is the adapter's note about degraded input: a payload type it did
	// not recognize, or a media part whose metadata was incomplete. A malformed
	// customer message still becomes a usable row and the reason stays visible.
	ParseNote string
}

// MessageSink receives one parsed inbound message.
//
// The caller owns persistence and deduplication: store the message, resolve the
// customer, thread the conversation and mark the provider event processed in one
// transaction, then return nil. Returning ErrDuplicate says "already stored"
// without failing the delivery; any other error stops processing at that event.
type MessageSink func(ctx context.Context, msg InboundMessage) error

// StatusSink receives one delivery answer, with the same contract as MessageSink.
type StatusSink func(ctx context.Context, status StatusUpdate) error

// Sender delivers one message through an account.
type Sender interface {
	Send(ctx context.Context, acct Account, creds Credentials, msg OutboundMessage) (SendResult, error)
}

// MediaStream is one downloaded attachment. Content is non-nil and must be
// closed by the caller, which is what releases the HTTP response behind it.
type MediaStream struct {
	Filename    string
	ContentType string
	SizeBytes   int64
	Content     io.ReadCloser
}

// MediaFetcher retrieves the bytes behind an inbound MediaRef.
//
// The provider's media URLs expire within minutes and require the same bearer
// token as the API, so a webhook payload never carries the file: it carries an
// id this interface turns into a stream. Callers fetch eagerly, in a job, and
// store the result, because a fetch that waits for a human to open the
// conversation finds a dead link.
type MediaFetcher interface {
	FetchMedia(ctx context.Context, acct Account, creds Credentials, media MediaRef) (MediaStream, error)
}

// WebhookEvent is one interpreted delivery.
type WebhookEvent struct {
	// AccountKey identifies the provider account targeted by this event. It is
	// resolved to a tenant-owned channel_accounts row by the application, never
	// interpreted as an internal account id.
	AccountKey string
	// DeliveryID is the key provider_events dedupes on
	// (provider_events_org_provider_delivery_key). The provider does not label
	// every delivery uniquely, so the adapter synthesizes this from the message
	// id and the event kind, which makes a redelivery of the same status
	// idempotent while keeping 'sent' and 'delivered' for one wamid distinct.
	DeliveryID string
	// Type is provider_events.event_type, e.g. "message.received".
	Type string

	Message *InboundMessage
	Status  *StatusUpdate

	// Payload is the provider's own JSON for this event, stored verbatim so a
	// future interpreter can read what today's adapter ignored.
	Payload json.RawMessage
}

// WebhookBatch is one verified webhook delivery, which can carry events for
// several accounts and several customers at once.
type WebhookBatch struct {
	// AccountKeys lists the sending-number identifiers this batch refers to, as
	// they appear in channel_accounts.settings. The caller resolves them to
	// account rows: the adapter has no database access, and a batch that spans
	// two tenants must not be silently attributed to one.
	AccountKeys []string
	Events      []WebhookEvent
	// Ignored counts changes this adapter understood but deliberately did not
	// turn into an event (a non-message field, or a status with no wamid).
	Ignored int
	// Note is a short description of what was ignored, for the operator log.
	Note string
}

// ErrDuplicate is returned by a sink to say "I already stored this". The caller
// treats the event as handled and marks the provider event processed.
var ErrDuplicate = errors.New("messaging: message already stored")

// ErrDeliveryUnknown wraps the error returned when the transport cannot tell
// whether the provider accepted a message. A sentinel on purpose: retrying this
// case messages the customer twice, so the caller must distinguish "we do not
// know" from "it failed" with errors.Is.
var ErrDeliveryUnknown = errors.New("messaging: delivery state unknown, reconcile before retry")

// ErrNotSubmitted marks a send that failed before the provider accepted any part
// of the request. Nothing was queued, so a retry cannot duplicate a message.
var ErrNotSubmitted = errors.New("messaging: message was not submitted")

// ErrRateLimited marks a refusal that means "ask again later" rather than
// "this message is wrong". It is a sentinel for the same reason ErrDeliveryUnknown
// is: the job layer must tell a quota answer apart from a permanent rejection,
// because requeuing the first with backoff is correct and requeuing the second is
// a pile of identical failed attempts.
var ErrRateLimited = errors.New("messaging: provider rate limited this account")

// ErrNotImplemented is returned by ForProvider for a provider the capability
// matrix knows about but this build has no adapter for. Callers must treat it as
// a configuration error: no retry makes an unimplemented connector appear.
var ErrNotImplemented = errors.New("messaging: provider has no adapter in this build")

// ConnectionProblem classifies a TestConnection or handshake failure so the UI
// can show the remedy instead of "connection failed".
type ConnectionProblem string

const (
	// ProblemUnreachable means DNS failed or the HTTPS request could not be
	// completed: no route to the provider.
	ProblemUnreachable ConnectionProblem = "server_unreachable"
	// ProblemTLS means the TLS handshake failed.
	ProblemTLS ConnectionProblem = "tls_mismatch"
	// ProblemTimeout means the provider accepted the request but did not answer
	// within the configured deadline.
	ProblemTimeout ConnectionProblem = "timed_out"
	// ProblemCredentials means the token was absent, expired or rejected. For
	// WhatsApp this is the most common operator error: a test token expires in 24
	// hours and a system-user token is revoked with the user.
	ProblemCredentials ConnectionProblem = "invalid_credentials"
	// ProblemPermissionDenied means the token is valid but not granted the
	// messaging scope for this business phone number.
	ProblemPermissionDenied ConnectionProblem = "permission_denied"
	// ProblemNumberNotConfigured means the business phone number id in settings
	// does not exist, or is not owned by this application.
	ProblemNumberNotConfigured ConnectionProblem = "number_not_configured"
	// ProblemRateLimited means the provider refused for quota reasons. The
	// configuration is correct; nothing is wrong to fix except timing.
	ProblemRateLimited ConnectionProblem = "rate_limited"
	// ProblemUnsupported means the settings ask for something this adapter will
	// not do, and names what is missing.
	ProblemUnsupported ConnectionProblem = "unsupported_configuration"
)

// ConnectionError is the error TestConnection and the webhook handshake return.
// Detail is already redacted; Problem is the machine-readable part.
type ConnectionError struct {
	Problem ConnectionProblem
	// Detail is a human-readable sentence for an operator. It names phone number
	// ids and error codes, never tokens.
	Detail string
	// Err is the underlying cause, for errors.Is and errors.As inspection.
	Err error
}

// Error implements error.
func (e *ConnectionError) Error() string {
	if e.Detail != "" {
		return fmt.Sprintf("messaging: %s: %s", e.Problem, e.Detail)
	}
	return fmt.Sprintf("messaging: %s", e.Problem)
}

// Unwrap exposes the underlying cause.
func (e *ConnectionError) Unwrap() error { return e.Err }

// Limits are the transport ceilings for one adapter instance, mirroring
// config.WhatsApp. They are passed in explicitly so an adapter never reads the
// environment itself, and so a test can prove a bound works without editing
// configuration.
type Limits struct {
	// RequestTimeout bounds one Graph API call, end to end. It is deliberately
	// shorter than a job's per-execution deadline so a hung provider call leaves
	// the handler time to record an Unknown send instead of being killed.
	RequestTimeout time.Duration
	// MaxResponseBytes caps how much of a provider response body is read, which
	// bounds what a webhook or a media metadata answer can cost in memory.
	MaxResponseBytes int64
	// MaxWebhookBodyBytes caps the raw webhook body verified and decoded in one
	// call. A provider body is attacker-adjacent input: it is bounded, never
	// trusted.
	MaxWebhookBodyBytes int64
	// MaxMediaBytes caps a single downloaded attachment.
	MaxMediaBytes int64
	// MaxTextBytes caps an outbound body. Beyond the provider's own limit the
	// message is refused here, with a message that says so, rather than by a
	// provider error that does not mention length.
	MaxTextBytes int
	// DialTimeout bounds TCP and TLS establishment separately from the request.
	DialTimeout time.Duration
}

// DefaultLimits returns conservative ceilings that still fit ordinary business
// messaging: a long reply, a photo, and a webhook burst.
func DefaultLimits() Limits {
	return Limits{
		RequestTimeout:      15 * time.Second,
		MaxResponseBytes:    4 << 20,
		MaxWebhookBodyBytes: 8 << 20,
		MaxMediaBytes:       50 << 20,
		MaxTextBytes:        4096,
		DialTimeout:         10 * time.Second,
	}
}

// WithDefaults normalizes limits a caller passed as a zero or partial struct.
func (l Limits) WithDefaults() Limits {
	d := DefaultLimits()
	if l.RequestTimeout <= 0 {
		l.RequestTimeout = d.RequestTimeout
	}
	if l.MaxResponseBytes <= 0 {
		l.MaxResponseBytes = d.MaxResponseBytes
	}
	if l.MaxWebhookBodyBytes <= 0 {
		l.MaxWebhookBodyBytes = d.MaxWebhookBodyBytes
	}
	if l.MaxMediaBytes <= 0 {
		l.MaxMediaBytes = d.MaxMediaBytes
	}
	if l.MaxTextBytes <= 0 {
		l.MaxTextBytes = d.MaxTextBytes
	}
	if l.DialTimeout <= 0 {
		l.DialTimeout = d.DialTimeout
	}
	return l
}

// CredentialResolver supplies opened credentials for one account. Adapters need
// it to satisfy Provider.TestConnection, which takes only an Account; the
// application wires it to its channel_credentials table plus secrets.Registry.
type CredentialResolver interface {
	ResolveCredentials(ctx context.Context, acct Account) (Credentials, error)
}

// CredentialResolverFunc adapts a function to CredentialResolver.
type CredentialResolverFunc func(ctx context.Context, acct Account) (Credentials, error)

// ResolveCredentials implements CredentialResolver.
func (f CredentialResolverFunc) ResolveCredentials(ctx context.Context, acct Account) (Credentials, error) {
	return f(ctx, acct)
}

// Deps are the collaborators an adapter needs. It is provider-neutral so the
// registry can hand the same value to every factory.
type Deps struct {
	Limits Limits
	// Credentials is required for Provider.TestConnection; adapters return a
	// clear error when it is missing.
	Credentials CredentialResolver
	// Clock stamps parsed provider events whose timestamp the payload omitted.
	Clock clock.Clock
	// Log receives run-level events. nil discards them, which is what tests want.
	// The platform logger redacts every line, so adapter log attributes still
	// must not carry message bodies or tokens.
	Log *observability.Logger
}

// WithDefaults fills limits the caller left zeroed, and a clock the caller left
// nil. Adapters build their Deps through it, so a zero-valued Limits can never
// reach an HTTP client.
func (d Deps) WithDefaults() Deps {
	d.Limits = d.Limits.WithDefaults()
	if d.Clock == nil {
		d.Clock = clock.Real{}
	}
	return d
}

// NormalizeNumberIdentity turns a provider-reported or operator-typed phone
// number into the E.164 form customer_identities stores for kind 'phone'.
//
// WhatsApp reports wa_id as digits with no plus and no punctuation; the same
// person typed into a form arrives as "+91 98765 43210". Comparing those two
// forms by hand is how one customer ends up with two profiles, so normalization
// is one function every caller shares. It returns "" for anything that is not
// plausibly a phone number, which the caller must surface rather than store.
func NormalizeNumberIdentity(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	hasPlus := s[0] == '+'
	body := s
	if hasPlus {
		body = s[1:]
	}
	var digits strings.Builder
	digits.Grow(len(body))
	for _, r := range body {
		switch {
		case r >= '0' && r <= '9':
			digits.WriteRune(r)
		case r == ' ' || r == '-' || r == '(' || r == ')' || r == '.':
			continue
		default:
			return ""
		}
	}
	out := digits.String()
	if len(out) < 6 || len(out) > 15 {
		return ""
	}
	return "+" + out
}
