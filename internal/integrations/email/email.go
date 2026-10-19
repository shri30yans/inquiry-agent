// Package email owns the provider-neutral contract for connected email accounts:
// capabilities, sync, send and the message shapes in between. No protocol code,
// SQL or credentials live here; adapters sit in subpackages and register in
// registry.go's capability matrix. An adapter never persists anything and never
// claims a delivery the provider did not confirm.
package email

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/clock"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/config"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/observability"
)

// ChannelEmail is the channel_accounts.channel value for every provider here.
const ChannelEmail = "email"

// Capabilities is what one provider can do, persisted as JSON in
// channel_accounts.capabilities. Report false rather than faking a capability:
// the scheduler stops polling a provider that claims push it cannot deliver.
type Capabilities struct {
	// Push means the provider notifies this application when mail arrives, so
	// the scheduler need not poll.
	Push              bool `json:"push"`
	ServerSideThreads bool `json:"server_side_threads"`
	ServerSideSearch  bool `json:"server_side_search"`
	Attachments       bool `json:"attachments"`
	// ReadReceipts means the provider reports whether the recipient opened the
	// message; no email protocol does this reliably.
	ReadReceipts bool `json:"read_receipts"`
	Templates    bool `json:"templates"`
}

// Provider is the identity and connection surface of one mailbox provider, and
// must be safe for concurrent use: one instance serves every account of that
// provider.
type Provider interface {
	// Channel returns the channel_accounts.channel value, "email".
	Channel() string
	// Provider returns the adapter identity stored with the connected account.
	Provider() string
	// Capabilities takes no context: it is a static property of the adapter,
	// answerable before any credential exists.
	Capabilities() Capabilities
	// TestConnection verifies the account's settings and credentials, resolved
	// through Deps.Credentials. Its error is actionable and secret-free:
	// provider error text passes through secrets.Redact.
	TestConnection(ctx context.Context, acct Account) error
}

// ConnectionTester verifies a mailbox whose credentials the caller has already
// opened; Provider.TestConnection is the settings-only form the UI uses.
type ConnectionTester interface {
	TestConnectionWithCredentials(ctx context.Context, acct Account, creds Credentials) error
}

type InboxConnectionTester interface {
	TestInboxConnection(ctx context.Context, acct Account, creds Credentials) error
}

type OutboxConnectionTester interface {
	TestOutboxConnection(ctx context.Context, acct Account, creds Credentials) error
}

// Account is one connected provider account. It carries no secret material;
// credentials arrive separately.
type Account struct {
	ID          string
	OrgID       string
	Provider    string
	Address     string
	DisplayName string
	Settings    json.RawMessage
}

// Credentials holds opened (plaintext-in-memory) secrets for one account, all
// fields optional. Never log it: RedactedString is the only log-safe form.
type Credentials struct {
	// Values are opaque to the platform. Credential names and their semantics
	// belong to the provider adapter that consumes them.
	Values map[string]string
}

// RedactedString lists which secret fields are populated without revealing them.
func (c Credentials) RedactedString() string {
	if len(c.Values) == 0 {
		return "credentials(empty)"
	}
	return fmt.Sprintf("credentials(%d values)", len(c.Values))
}

// Mailbox is one RFC 5322 address with its optional display name.
type Mailbox struct {
	Address     string
	DisplayName string
}

// Attachment is one MIME part the caller owns: Content must be closed, which
// releases the memory or socket behind it, and the adapter never writes it to
// disk.
type Attachment struct {
	Filename    string
	ContentType string
	Size        int64
	Content     io.ReadCloser
	// Inline marks a part referenced by a CID in the HTML body, not a file to save.
	Inline bool
}

// AttachmentSource is an outbound attachment the caller can stream. Open may be
// called again on a retry after an Unknown result, so it must not hand back a
// one-shot reader.
type AttachmentSource struct {
	Filename    string
	ContentType string
	// ContentID is required for inline parts so the body can reference them with cid:.
	ContentID string
	Inline    bool
	// Size is the advertised byte size, 0 means unknown; the adapter enforces its
	// ceiling either way.
	Size int64
	Open func() (io.ReadCloser, error)
}

// AttachmentReader enumerates an outbound message's attachments lazily, so a
// sender can retry without the caller rebuilding the list.
type AttachmentReader func(ctx context.Context) ([]AttachmentSource, error)

// OutboundMessage is a message to send through a mailbox.
type OutboundMessage struct {
	// InternetMessageID is the durable RFC 5322 identity reserved by the
	// application before submission. Adapters must preserve it on the wire.
	// Empty remains supported for standalone adapter callers.
	InternetMessageID string

	To      []Mailbox
	Cc      []Mailbox
	Bcc     []Mailbox
	Subject string

	TextBody string
	HTMLBody string

	// ReplyToProviderThreadID is the provider's opaque identifier for an
	// existing conversation, when the provider offers server-side threads.
	ReplyToProviderThreadID string

	// InReplyTo is the Message-ID (angle brackets optional) being answered; empty
	// means a new conversation.
	InReplyTo string
	// References is the parent's list. The adapter appends InReplyTo,
	// de-duplicates and bounds the length, so stored values can be passed as-is.
	References []string

	// ListIDsForThreading is the List-Id header value, e.g.
	// "<support.example.com>". A reply that drops it breaks the thread on the
	// recipient's side.
	ListIDsForThreading string

	ReplyTo  *Mailbox
	FromName string

	// AttachmentReader supplies attachments, nil for a body-only message.
	AttachmentReader AttachmentReader
}

// SendState is what the provider actually confirmed about one send.
type SendState int

const (
	// SendStateUnknown is zero on purpose: a forgotten assignment cannot look
	// like success, and the caller must reconcile before retrying.
	SendStateUnknown SendState = iota
	// SendStateSubmitted means the provider queued the message for later handling.
	SendStateSubmitted
	// SendStateAcceptedByProvider means the provider accepted the request; it does
	// not necessarily mean the recipient received or read it.
	SendStateAcceptedByProvider
	// SendStateRejected means the provider refused the message.
	SendStateRejected
)

// String implements fmt.Stringer for logs.
func (s SendState) String() string {
	switch s {
	case SendStateUnknown:
		return "unknown"
	case SendStateSubmitted:
		return "submitted"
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
	// ProviderMessageID identifies the attempt, including when the outcome is
	// unknown and later reconciliation needs to look it up.
	ProviderMessageID string
	// ProviderCode is the provider's numeric response code, when it has one.
	ProviderCode int
	// Detail is a short, secret-free explanation of the provider response.
	Detail string
}

// SyncCursor is a provider-owned resume position persisted by the platform.
type SyncCursor struct {
	// Value is opaque to the platform and interpreted only by the provider.
	Value string
}

// IsZero reports whether the cursor holds no position at all.
func (c SyncCursor) IsZero() bool {
	return c.Value == ""
}

// SyncResult describes one synchronization run.
type SyncResult struct {
	// Fetched counts messages retrieved from the provider, duplicates included.
	Fetched int
	// Created counts messages the sink accepted and stored.
	Created int
	// Duplicates counts messages the sink reported as already stored.
	Duplicates int
	// Rebuilt counts messages replayed after a provider cursor reset.
	Rebuilt int
	// CursorReset reports whether a provider invalidated its prior cursor.
	CursorReset bool
	// NewCursor is the position to persist; on an error return it is still the
	// safe resume point, never past a message the sink rejected.
	NewCursor SyncCursor
}

// InboundMessage is one parsed message as the platform needs to see it; a
// truncated body is still stored and shown, never dropped.
type InboundMessage struct {
	// ProviderMessageID is the opaque message identity used for deduplication.
	ProviderMessageID string
	// ProviderThreadID identifies the provider's conversation when available.
	ProviderThreadID string
	// InternetMessageID is the RFC 5322 Message-ID header without angle
	// brackets; threading and cross-scope, cross-account dedupe key on it.
	InternetMessageID string

	InReplyTo  string
	References []string

	// ReceivedAt is the mailbox server arrival time, distinct from the sender Date header.
	ReceivedAt time.Time
	Date       time.Time
	From       Mailbox
	To         []Mailbox
	Cc         []Mailbox

	Subject  string
	TextBody string
	HTMLBody string

	// Headers holds the preserved envelope headers in canonical form (Subject,
	// Message-ID, References, List-Id).
	Headers map[string]string

	BodyTruncated bool
	TruncatedAt   int

	Attachments []Attachment

	// ParseNote is the adapter's note on degraded input (a parse error, a skipped
	// oversized attachment), empty means a clean parse. It exists so a malformed
	// reply still becomes a usable row instead of aborting the batch, and the
	// reason stays visible to support staff rather than only in a rotated log.
	ParseNote string
}

// MessageSink receives one parsed message at a time. The caller owns persistence
// and deduplication: message, customer, thread and cursor in one transaction.
// Returning ErrDuplicate says "already have it" without failing the run; any
// other error stops it at that message and the adapter will not advance past it.
type MessageSink func(ctx context.Context, msg InboundMessage) error

// Synchronizer ingests inbound mail for one account.
type Synchronizer interface {
	// InitialSync performs the first full ingestion from the oldest message and
	// returns the cursor to persist; limit <= 0 means the adapter's batch ceiling.
	InitialSync(ctx context.Context, acct Account, creds Credentials, limit int, sink MessageSink) (SyncResult, error)

	// SyncSince fetches messages after cursor. Providers may invalidate a cursor,
	// which requires a rebuild; the sink must deduplicate on its own keys.
	SyncSince(ctx context.Context, acct Account, creds Credentials, cursor SyncCursor, limit int, sink MessageSink) (SyncResult, error)
}

// SettingsNormalizer validates and canonicalizes the provider-owned settings
// document. The platform stores and passes it through without decoding it.
type SettingsNormalizer interface {
	NormalizeSettings(json.RawMessage) (json.RawMessage, error)
}

type InboxSetup struct {
	Server   string `json:"server"`
	Port     int    `json:"port"`
	Username string `json:"username"`
}

type OutboxSetup struct {
	Server   string `json:"server"`
	Port     int    `json:"port"`
	Username string `json:"username"`
}

type Setup struct {
	Inbox  InboxSetup  `json:"inbox"`
	Outbox OutboxSetup `json:"outbox"`
}

type SetupSecrets struct {
	Inbox  string `json:"inbox"`
	Outbox string `json:"outbox"`
}

type SetupAdapter interface {
	UpdateSetup(existing json.RawMessage, setup Setup, direction string) (json.RawMessage, error)
	SetupForUI(raw json.RawMessage) (Setup, error)
	SetupCredentials(secrets SetupSecrets, direction string) (Credentials, error)
}

// CredentialValidator checks provider-owned credential identifiers before the
// platform encrypts and stores their values.
type CredentialValidator interface {
	ValidateCredentialKeys([]string) error
}

// SyncScopeResolver returns the provider-owned identity of one sync stream,
// such as a label or provider mailbox. The returned scope is opaque to the
// platform and is only used to key that stream's cursor.
type SyncScopeResolver interface {
	SyncScope(context.Context, Account) (string, error)
}

// Sender delivers one message through an account.
type Sender interface {
	Send(ctx context.Context, acct Account, creds Credentials, msg OutboundMessage) (SendResult, error)
}

// ErrDuplicate is returned by a MessageSink for a message it already stored; the
// adapter counts it in SyncResult.Duplicates and keeps advancing the cursor.
var ErrDuplicate = errors.New("email: message already stored")

// ErrDeliveryUnknown wraps the error returned when the transport cannot tell
// whether the provider accepted the message. Retry it blindly and the customer
// gets emailed twice, so reconcile first; SendResult.ProviderMessageID names the
// message to look for.
var ErrDeliveryUnknown = errors.New("email: delivery state unknown, reconcile before retry")

// ErrNotSubmitted marks a send that failed before anything was queued, so a
// retry cannot duplicate mail.
var ErrNotSubmitted = errors.New("email: message was not submitted")

// ConnectionProblem classifies a TestConnection failure so the UI can show the
// right remedy instead of "connection failed".
type ConnectionProblem string

const (
	// ProblemUnreachable means DNS failed or TCP was refused or timed out.
	ProblemUnreachable ConnectionProblem = "server_unreachable"
	// ProblemTLS means TLS failed: it is unavailable, the certificate did not
	// verify, or its name does not match the host.
	ProblemTLS ConnectionProblem = "tls_mismatch"
	// ProblemCredentials means the server refused the authentication exchange:
	// wrong password or username, an expired token, 2-step blocking an app password.
	ProblemCredentials ConnectionProblem = "invalid_credentials"
	// ProblemMailboxNotFound means authentication worked but the requested scope is absent.
	ProblemMailboxNotFound ConnectionProblem = "mailbox_not_found"
	// ProblemProtocol means the provider endpoint did not speak a supported protocol.
	ProblemProtocol ConnectionProblem = "not_a_mail_server"
	// ProblemTimeout means the server stopped answering within the deadline.
	ProblemTimeout ConnectionProblem = "timed_out"
	// ProblemUnsupported means the settings ask for something the adapter will
	// not do, e.g. cleartext where TLS is mandated.
	ProblemUnsupported ConnectionProblem = "unsupported_configuration"
	// ProblemNotImplemented means the provider has no adapter in this build.
	ProblemNotImplemented ConnectionProblem = "not_implemented"
)

// ConnectionError is the error TestConnection returns: Problem is the
// machine-readable part and Detail is already redacted.
type ConnectionError struct {
	Problem ConnectionProblem
	// Detail names the affected endpoint or scope, never credentials.
	Detail string
	Err    error
}

// Error implements error.
func (e *ConnectionError) Error() string {
	if e.Detail != "" {
		return fmt.Sprintf("email: %s: %s", e.Problem, e.Detail)
	}
	return fmt.Sprintf("email: %s", e.Problem)
}

// Unwrap exposes the underlying cause.
func (e *ConnectionError) Unwrap() error { return e.Err }

// Limits are the transport ceilings for one adapter instance, mirroring
// config.Mail. They are injected, so an adapter never reads the environment and a
// test can prove a bound without editing configuration.
type Limits struct {
	// PollInterval is the cadence for accounts with no push. Adapters do not
	// schedule themselves; this is carried here for the caller that does.
	PollInterval time.Duration
	// MaxSyncBatch caps how many messages one sync batch requests.
	MaxSyncBatch int
	// MaxMessageBytes caps the body fetched from the provider; beyond it the
	// adapter reads a prefix and sets BodyTruncated.
	MaxMessageBytes int64
	// MaxAttachmentBytes caps a single attachment handed to the sink.
	MaxAttachmentBytes int64
	// MaxAttachments caps how many attachments are enumerated at all.
	MaxAttachments int
	// MaxSendBytes caps the total serialized outbound message.
	MaxSendBytes int64
	// DialTimeout bounds TCP connection establishment.
	DialTimeout time.Duration
	// SendTimeout bounds one provider submission.
	SendTimeout time.Duration
	// ReadTimeout bounds a provider read operation that otherwise stops responding.
	ReadTimeout time.Duration
}

// LimitsFromMail maps process-level email limits into the adapter contract.
func LimitsFromMail(mail config.Mail) Limits {
	return (Limits{
		PollInterval: mail.PollInterval, MaxSyncBatch: mail.MaxSyncBatch,
		MaxMessageBytes: mail.MaxMessageBytes, MaxAttachmentBytes: mail.MaxAttachmentBytes,
		DialTimeout: mail.DialTimeout, SendTimeout: mail.SendTimeout, ReadTimeout: mail.ReadTimeout,
	}).WithDefaults()
}

func (l Limits) WithDefaults() Limits {
	d := DefaultLimits()
	if l.PollInterval <= 0 {
		l.PollInterval = d.PollInterval
	}
	if l.MaxSyncBatch <= 0 {
		l.MaxSyncBatch = d.MaxSyncBatch
	}
	if l.MaxMessageBytes <= 0 {
		l.MaxMessageBytes = d.MaxMessageBytes
	}
	if l.MaxAttachmentBytes <= 0 {
		l.MaxAttachmentBytes = d.MaxAttachmentBytes
	}
	if l.MaxAttachments <= 0 {
		l.MaxAttachments = d.MaxAttachments
	}
	if l.MaxSendBytes <= 0 {
		// Derived rather than defaulted: a serialized message carries its
		// attachments plus encoding overhead, so a fixed ceiling would reject
		// legal messages whenever the attachment ceiling is raised.
		l.MaxSendBytes = sendBytesPerAttachmentByte * l.MaxAttachmentBytes
	}
	if l.DialTimeout <= 0 {
		l.DialTimeout = d.DialTimeout
	}
	if l.SendTimeout <= 0 {
		l.SendTimeout = d.SendTimeout
	}
	if l.ReadTimeout <= 0 {
		// The silence budget follows the submission timeout, so one knob moves both.
		l.ReadTimeout = readTimeoutPerSendTimeout * l.SendTimeout
	}
	return l
}

const (
	sendBytesPerAttachmentByte = 2
	readTimeoutPerSendTimeout  = 4
)

type CredentialResolver interface {
	ResolveCredentials(ctx context.Context, acct Account) (Credentials, error)
}

type CredentialResolverFunc func(ctx context.Context, acct Account) (Credentials, error)

func (f CredentialResolverFunc) ResolveCredentials(ctx context.Context, acct Account) (Credentials, error) {
	return f(ctx, acct)
}

// DefaultLimits returns conservative ceilings that still admit ordinary business
// mail.
func DefaultLimits() Limits {
	return Limits{
		PollInterval:       45 * time.Second,
		MaxSyncBatch:       50,
		MaxMessageBytes:    10 << 20,
		MaxAttachmentBytes: 10 << 20,
		MaxAttachments:     50,
		MaxSendBytes:       sendBytesPerAttachmentByte * (10 << 20),
		DialTimeout:        30 * time.Second,
		SendTimeout:        30 * time.Second,
		ReadTimeout:        readTimeoutPerSendTimeout * 30 * time.Second,
	}
}

type Deps struct {
	Limits      Limits
	Credentials CredentialResolver
	Clock       clock.Clock
	Log         *observability.Logger
}

// WithDefaults fills limits that the caller left zeroed. Adapters in other
// packages build their Deps through it, so a zero-valued Limits can never reach
// a fetch loop.
func (d Deps) WithDefaults() Deps {
	d.Limits = d.Limits.WithDefaults()
	if d.Clock == nil {
		d.Clock = clock.Real{}
	}
	return d
}
