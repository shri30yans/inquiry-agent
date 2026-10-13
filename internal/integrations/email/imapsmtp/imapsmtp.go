// Package imapsmtp implements the email contract over standard protocols:
// IMAP4rev1/rev2 for inbound mail (github.com/emersion/go-imap/v2) and SMTP
// for outbound mail (github.com/emersion/go-smtp), with MIME parsed by
// github.com/jhillyerd/enmime.
//
// Ownership: the wire. This package speaks protocols and nothing else. It does
// not open credentials (the caller decrypts channel_credentials and hands a
// Credentials value in), it does not write attachments to storage, and it does
// not persist a cursor: parsed messages go to the caller's MessageSink so the
// message, the customer, the thread and the sync position commit in one
// transaction the caller controls.
//
// Layout, and why:
//
//   - transport.go declares imapSession and smtpConn. They are the entire IMAP
//     and SMTP surface the sync and send logic uses. emersion/go-imap v2 is a
//     beta, so beta.9 can break API; the point of the interface is that the
//     breakage then costs one file (emersion.go), not a rewrite of the
//     synchronization algorithm.
//   - emersion.go is the only production file that imports go-imap/imapclient
//     and go-smtp; live_test.go exercises their in-process servers.
//   - cursor.go holds the UIDVALIDITY and cursor arithmetic as pure functions,
//     because those decisions are what determine whether a customer's mail is
//     duplicated or lost, and they must be testable without a server.
package imapsmtp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	"github.com/zyphrlabs/inquiry-agent/internal/integrations/email"
)

// ProviderName is the channel_accounts.provider value this adapter serves.
const ProviderName = "imap_smtp"

// Adapter is the IMAP+SMTP implementation of the email contract. One Adapter
// serves every account of this provider; it holds only configuration.
type Adapter struct {
	deps email.Deps
	// dial is the seam that turns settings plus credentials into a live
	// protocol session. Tests replace it to run the sync and send logic against
	// an in-process server without touching the network stack twice.
	dial dialer
}

// New builds the adapter with explicit dependencies. Zero limits are replaced
// with the conservative defaults from email.DefaultLimits.
func New(deps email.Deps) *Adapter {
	deps = deps.WithDefaults()
	return &Adapter{deps: deps, dial: &emersionDialer{}}
}

// NewWithDialer is the test constructor: it injects a dialer while keeping the
// real synchronization and sending logic. Production code must use New or
// email.ForProvider.
func NewWithDialer(deps email.Deps, d dialer) *Adapter {
	return &Adapter{deps: deps.WithDefaults(), dial: d}
}

// init registers the adapter so email.ForProvider("imap_smtp") works for any
// binary that links this package.
func init() {
	if err := email.DeclareProvider(ProviderName, New(email.Deps{}).Capabilities()); err != nil {
		panic("imapsmtp: provider declaration failed: " + err.Error())
	}
	if err := email.RegisterProvider(ProviderName, func(deps email.Deps) (email.Provider, error) {
		return New(deps), nil
	}); err != nil {
		// A duplicate registration is a wiring bug that cannot be recovered
		// from at runtime: two packages claiming one provider name means
		// accounts silently sync through the wrong transport.
		panic("imapsmtp: provider registration failed: " + err.Error())
	}
}

// Channel implements email.Provider.
func (a *Adapter) Channel() string { return email.ChannelEmail }

// Provider implements email.Provider.
func (a *Adapter) Provider() string { return ProviderName }

// Capabilities implements email.Provider.
//
// This is the honest floor for standards-based mail, not a probe of the
// connected server:
//
//   - Push is false. IMAP IDLE can hold a connection open and be told about new
//     mail, but that is a polling accelerator bound to one live socket, not a
//     provider notification the scheduler can rely on. Reporting true would
//     stop the poll loop and stall mail when the socket drops.
//   - ServerSideThreads is false: RFC 5256 THREAD is rarely enabled and gives
//     sequence numbers, not conversation ids, so threading is reconstructed
//     from In-Reply-To and References headers.
//   - ServerSideSearch is true: UID SEARCH is what incremental sync runs on.
//   - Attachments is true: MIME is parsed in full.
//   - ReadReceipts and Templates are false: nothing here implements them.
//
// A specific server may offer more (a real capability probe happens in
// TestConnection's detail text); the platform's behaviour must not depend on it
// unless every server in the fleet can be verified to have it.
func (a *Adapter) Capabilities() email.Capabilities {
	return email.Capabilities{
		Push:              false,
		ServerSideThreads: false,
		ServerSideSearch:  true,
		Attachments:       true,
		ReadReceipts:      false,
		Templates:         false,
	}
}

func (a *Adapter) NormalizeSettings(raw json.RawMessage) (json.RawMessage, error) {
	settings, err := DecodeSettings(raw)
	if err != nil {
		return nil, err
	}
	settings, err = settings.Normalized()
	if err != nil {
		return nil, err
	}
	return json.Marshal(settings)
}

func (a *Adapter) ValidateCredentialKeys(keys []string) error {
	allowed := map[string]struct{}{
		"imap_login": {}, "smtp_login": {}, "imap_oauth": {}, "smtp_oauth": {},
	}
	for _, key := range keys {
		if _, ok := allowed[key]; !ok {
			return fmt.Errorf("imapsmtp: unsupported credential key %q", key)
		}
	}
	return nil
}

func (a *Adapter) SyncScope(_ context.Context, acct email.Account) (string, error) {
	settings, err := resolveSettings(acct)
	if err != nil {
		return "", err
	}
	return settings.Mailbox, nil
}

// TestConnection implements email.Provider. Credentials come from the wired
// email.CredentialResolver.
func (a *Adapter) TestConnection(ctx context.Context, acct email.Account) error {
	if a.deps.Credentials == nil {
		return &email.ConnectionError{
			Problem: email.ProblemUnsupported,
			Detail: "no credential resolver is wired into this adapter, so the mailbox password " +
				"cannot be read; use TestConnectionWithCredentials or configure email.Deps.Credentials",
			Err: errNoCredentialResolver,
		}
	}
	creds, err := a.deps.Credentials.ResolveCredentials(ctx, acct)
	if err != nil {
		return &email.ConnectionError{
			Problem: email.ProblemUnsupported,
			Detail:  "the stored credentials for this mailbox could not be read",
			Err:     err,
		}
	}
	return a.TestConnectionWithCredentials(ctx, acct, creds)
}

// TestConnectionWithCredentials implements email.ConnectionTester.
//
// It verifies both configured directions without sending mail.
func (a *Adapter) TestConnectionWithCredentials(ctx context.Context, acct email.Account, creds email.Credentials) error {
	if err := a.TestInboxConnection(ctx, acct, creds); err != nil {
		return err
	}
	return a.TestOutboxConnection(ctx, acct, creds)
}

func (a *Adapter) TestInboxConnection(ctx context.Context, acct email.Account, creds email.Credentials) error {
	settings, err := resolveSettings(acct)
	if err != nil {
		return &email.ConnectionError{
			Problem: email.ProblemUnsupported,
			Detail:  redact(err.Error()),
			Err:     err,
		}
	}
	if err := requireIMAPHost(settings); err != nil {
		return err
	}
	if err := imapProfile.requireCredential(creds); err != nil {
		return connectionProblem(email.ProblemUnsupported, err.Error(), err)
	}

	sess, err := a.dial.dialIMAP(ctx, acct, settings, creds, a.deps.Limits)
	if err != nil {
		return err // dialIMAP already classifies the failure
	}
	defer func() { _ = sess.close() }()

	// LIST proves the authenticated session can enumerate folders, which is a
	// different failure mode from SELECT: some relays authenticate fine and then
	// refuse everything else.
	if _, err := sess.listMailboxes(); err != nil {
		return classifyTransportError(err, settings.Mailbox)
	}
	// SELECT proves the configured folder exists and reports a UIDVALIDITY. An
	// empty mailbox is a working mailbox, so NumMessages == 0 is not a failure;
	// the operator sees "connected" and the sync reports zero fetched.
	if _, err := sess.selectMailbox(settings.Mailbox); err != nil {
		return classifyTransportError(err, settings.Mailbox)
	}
	return nil
}

func (a *Adapter) TestOutboxConnection(ctx context.Context, acct email.Account, creds email.Credentials) error {
	settings, err := resolveSettings(acct)
	if err != nil {
		return &email.ConnectionError{Problem: email.ProblemUnsupported, Detail: redact(err.Error()), Err: err}
	}
	if err := requireSMTPHost(settings); err != nil {
		return err
	}
	if err := smtpProfile.requireCredential(creds); err != nil {
		return connectionProblem(email.ProblemUnsupported, err.Error(), err)
	}
	smtp, err := a.dial.dialSMTP(ctx, acct, settings, creds, a.deps.Limits)
	if err != nil {
		return err
	}
	defer func() { _ = smtp.close() }()
	return nil
}

// log emits an adapter event through the wired logger. Message content and
// credentials never reach it; the values logged are identifiers and counts.
func (a *Adapter) log(ctx context.Context, level slog.Level, msg string, attrs ...slog.Attr) {
	if a.deps.Log == nil {
		return
	}
	a.deps.Log.LogAttrs(ctx, level, msg, attrs...)
}

// requireIMAPHost and requireSMTPHost keep one rule in one place: an account
// that names no server cannot be used, and that must be caught before dialling
// an empty host name. TestConnection, synchronization and sending all check
// through these.
func requireIMAPHost(settings AccountSettings) error {
	if settings.IMAPHost == "" {
		return connectionProblem(email.ProblemUnsupported, "imap_host is required", nil)
	}
	return nil
}

func requireSMTPHost(settings AccountSettings) error {
	if settings.SMTPHost == "" {
		return connectionProblem(email.ProblemUnsupported, "smtp_host is required", nil)
	}
	return nil
}

// errNoCredentialResolver is returned when Provider.TestConnection is called on
// an adapter that was built without one.
var errNoCredentialResolver = errors.New("imapsmtp: no email.CredentialResolver in Deps")

// resolveSettings normalizes the account settings for protocol use.
func resolveSettings(acct email.Account) (AccountSettings, error) {
	s, err := DecodeSettings(acct.Settings)
	if err != nil {
		return s, fmt.Errorf("imapsmtp: account %s: %w", acct.ID, err)
	}
	return s, nil
}

// imapUser picks the username for the IMAP login: an explicit
// Credentials.IMAPUser wins, then Settings.IMAPUser, then the mailbox address.
// The precedence matters for Gmail, where the login name is the full address
// but operators frequently type the local part in the settings form.
func imapUser(acct email.Account, settings AccountSettings, creds email.Credentials) string {
	return firstNonEmpty(creds.Values["imap_user"], settings.IMAPUser, acct.Address)
}

// smtpUser picks the username for the SMTP login with the same precedence.
func smtpUser(acct email.Account, settings AccountSettings, creds email.Credentials) string {
	return firstNonEmpty(creds.Values["smtp_user"], settings.SMTPUser, acct.Address)
}

// Compile-time proof that this adapter satisfies every interface the platform
// asks of it. Failing here is better than failing in the scheduler.
var (
	_ email.Provider               = (*Adapter)(nil)
	_ email.ConnectionTester       = (*Adapter)(nil)
	_ email.InboxConnectionTester  = (*Adapter)(nil)
	_ email.OutboxConnectionTester = (*Adapter)(nil)
	_ email.SetupAdapter           = (*Adapter)(nil)
	_ email.Synchronizer           = (*Adapter)(nil)
	_ email.Sender                 = (*Adapter)(nil)
)
