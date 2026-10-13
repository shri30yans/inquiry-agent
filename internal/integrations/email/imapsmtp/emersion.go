package imapsmtp

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/emersion/go-smtp"

	"github.com/zyphrlabs/inquiry-agent/internal/integrations/email"
)

// This is the production boundary for go-imap, go-smtp, and their client
// packages. go-sasl authentication is isolated in auth.go; live_test.go uses
// the protocol servers for end-to-end adapter checks. go-imap v2 is a beta,
// so the beta surface is quarantined here: a
// breaking change costs an adapter rewrite, not a change to the cursor logic,
// the parse rules or the delivery-state mapping, which are the parts carrying
// the correctness arguments and their tests.
//
// Three places where this beta is not context-aware, and what each costs:
//
//   - Neither client dials with a context. So this file dials its own net.Conn
//     with net.Dialer.DialContext and hands the library a conn. Every connection
//     therefore carries the configured DialTimeout, and cancellation is
//     delivered by closing the conn from a watchdog: one goroutine per
//     connection, which exits when the connection dies.
//   - imapclient hardcodes its own read timeouts (30s while waiting for a
//     response, 5min while reading a literal) and releases them between
//     commands, and none of that is configurable. email.Limits.ReadTimeout is
//     therefore enforced here as an inactivity deadline on the conn instead, so
//     the value in config still bounds a stuck connection. Because this adapter
//     never holds a connection open with IDLE, one silence budget is enough for
//     the whole connection.
//   - Neither client distinguishes "the server rejected this" from "the
//     connection died". That distinction IS the honest-delivery rule, so it is
//     reconstructed from the SMTP submission stage in smtpClientConn.submit
//     rather than inferred from a library error string.

// logoutTimeout bounds the best-effort IMAP LOGOUT/SMTP QUIT during teardown. A
// server that stops replying must not be able to hold a sync worker open past
// the point where the caller has already given up.
const logoutTimeout = 2 * time.Second

// emersionDialer implements dialer over the emersion clients.
type emersionDialer struct {
	// rootCAs is the test-only trust anchor. See the header comment in tls.go:
	// it is nil in every production path and only ever set by this package's
	// tests, which is why there is no InsecureSkipVerify anywhere in here.
	rootCAs *x509.CertPool
}

// withRootCAs returns a dialer that verifies chains against pool instead of the
// system store. Certificate verification and hostname checking both stay on.
func (d *emersionDialer) withRootCAs(pool *x509.CertPool) *emersionDialer {
	clone := *d
	clone.rootCAs = pool
	return &clone
}

var _ dialer = (*emersionDialer)(nil)

// dialTCP establishes the TCP connection for host:port.
func dialTCP(ctx context.Context, host string, port int, timeout time.Duration) (net.Conn, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	addr := net.JoinHostPort(host, strconv.Itoa(port))
	d := &net.Dialer{Timeout: timeout}
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", addr, err)
	}
	return conn, nil
}

// watchContext closes conn when ctx is done, and returns a stop function that
// must be deferred by whoever owns the conn.
//
// The goroutine is bounded: one per connection, exiting either because the
// context fired or because stop was called.
func watchContext(ctx context.Context, conn net.Conn) func() {
	done := make(chan struct{})
	var once sync.Once
	stop := func() { once.Do(func() { close(done) }) }
	go func() {
		select {
		case <-ctx.Done():
			_ = conn.Close()
		case <-done:
		}
	}()
	return stop
}

// idleDeadlineConn enforces an inactivity deadline on top of the timeouts the
// IMAP library applies itself. Each read and write re-arms it, so a live
// conversation is never cut short while a silent or black-holed peer cannot hold
// the reader goroutine forever.
type idleDeadlineConn struct {
	net.Conn
	idle time.Duration
}

func (c idleDeadlineConn) arm() {
	if c.idle > 0 {
		_ = c.Conn.SetDeadline(time.Now().Add(c.idle))
	}
}

func (c idleDeadlineConn) Read(b []byte) (int, error) {
	c.arm()
	return c.Conn.Read(b)
}

func (c idleDeadlineConn) Write(b []byte) (int, error) {
	c.arm()
	return c.Conn.Write(b)
}

// firstNonEmpty returns the first non-empty string, which is how login names
// fall back from Credentials to Settings.
func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

// imapClientSession implements imapSession over an imapclient.Client.
type imapClientSession struct {
	client *imapclient.Client
	// plain is the cleartext socket. Closing it is what reliably unblocks the
	// library's reader goroutine, including after a STARTTLS upgrade, because
	// the upgraded conn wraps this one.
	plain net.Conn
	stop  func()

	counters *unilateralCounters
	ctx      context.Context

	// mailbox is the folder currently selected, used only to make error
	// messages actionable.
	mailbox string
	// uidValidity is read by the sync layer through selectMailbox's return value;
	// kept here so close-and-retry paths can log it.
	uidValidity uint32
	capNames    []string
}

var _ imapSession = (*imapClientSession)(nil)

func (d *emersionDialer) dialIMAP(ctx context.Context, acct email.Account, settings AccountSettings, creds email.Credentials, limits email.Limits) (imapSession, error) {
	plain, err := dialTCP(ctx, settings.IMAPHost, settings.IMAPPort, limits.DialTimeout)
	if err != nil {
		return nil, classifyIMAPFailure(err, settings.Mailbox)
	}
	stop := watchContext(ctx, plain)
	// fail releases the half-built connection and classifies the cause. Every
	// early return below therefore hands the caller an email.ConnectionError:
	// the dial is where a wrong password, an unreachable host and a TLS mismatch
	// are decided, and a raw library error at that point is the one thing an
	// operator cannot act on.
	fail := func(cause error) (imapSession, error) {
		stop()
		_ = plain.Close()
		return nil, classifyIMAPFailure(cause, settings.Mailbox)
	}

	counters := &unilateralCounters{}
	options := &imapclient.Options{
		UnilateralDataHandler: &imapclient.UnilateralDataHandler{
			Expunge: func(uint32) { counters.expunge.Add(1) },
			Mailbox: func(data *imapclient.UnilateralDataMailbox) {
				counters.mailbox.Add(1)
				if data != nil && data.NumMessages != nil {
					counters.exists.Add(1)
				}
			},
			Fetch: func(*imapclient.FetchMessageData) { counters.fetch.Add(1) },
		},
	}

	var (
		client   *imapclient.Client
		startErr error
	)
	switch settings.IMAPTLS {
	case TLSModeImplicit:
		cfg, cfgErr := tlsConfig(settings.IMAPHost, d.rootCAs)
		if cfgErr != nil {
			return fail(cfgErr)
		}
		secure, hsErr := handshake(ctx, plain, cfg, limits.DialTimeout, plain.RemoteAddr().String())
		if hsErr != nil {
			return fail(hsErr)
		}
		client = imapclient.New(idleDeadlineConn{Conn: secure, idle: limits.ReadTimeout}, options)
		if err := waitForGreeting(ctx, client); err != nil {
			client.Close()
			return fail(err)
		}
	case TLSModeStartTLS:
		cfg, cfgErr := tlsConfig(settings.IMAPHost, d.rootCAs)
		if cfgErr != nil {
			return fail(cfgErr)
		}
		options.TLSConfig = cfg
		// NewStartTLS reads the greeting, sends STARTTLS and upgrades. A server
		// with no TLS answers the command with NO, and classifyStartTLSError
		// turns that refusal into the settings remedy. Either way there is no
		// code path that continues in cleartext.
		client, startErr = imapclient.NewStartTLS(idleDeadlineConn{Conn: plain, idle: limits.ReadTimeout}, options)
		if startErr != nil {
			if client != nil {
				client.Close()
			}
			return fail(classifyStartTLSError(startErr, settings))
		}
	default:
		client = imapclient.New(idleDeadlineConn{Conn: plain, idle: limits.ReadTimeout}, options)
		if err := waitForGreeting(ctx, client); err != nil {
			client.Close()
			return fail(err)
		}
	}

	caps, err := refreshCapabilities(ctx, client)
	if err != nil {
		client.Close()
		return fail(err)
	}

	choice, err := imapAuth(mechanismsFromCapabilities(capNames(caps)), imapUser(acct, settings, creds), creds)
	if err != nil {
		client.Close()
		return fail(classifyAuthNegotiation(err))
	}
	if err := authenticateIMAP(client, choice, caps); err != nil {
		client.Close()
		return fail(err)
	}

	// LOGIN and AUTHENTICATE invalidate the capability list, and the post-auth
	// list is what TestConnection reports.
	caps, err = refreshCapabilities(ctx, client)
	if err != nil {
		client.Close()
		return fail(err)
	}

	return &imapClientSession{
		client:   client,
		plain:    plain,
		stop:     stop,
		counters: counters,
		ctx:      ctx,
		capNames: capNames(caps),
		mailbox:  "",
	}, nil
}

// classifyStartTLSError turns "the server does not speak STARTTLS" into a TLS
// configuration problem rather than a generic unreachability, because the fix is
// in the account settings (port 993) and not in the network.
func classifyStartTLSError(err error, settings AccountSettings) error {
	if strings.Contains(strings.ToLower(err.Error()), "starttls") {
		return connectionProblem(email.ProblemTLS,
			fmt.Sprintf("imap_tls=starttls requires the server at %s:%d to advertise STARTTLS, and it does not. "+
				"If this is an implicit-TLS port (993), set imap_tls=implicit.",
				settings.IMAPHost, settings.IMAPPort), err)
	}
	return err
}

// waitForGreeting reads the server's initial response, turning a cancellation
// into the context error instead of a socket error.
func waitForGreeting(ctx context.Context, client *imapclient.Client) error {
	if err := client.WaitGreeting(); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		return err
	}
	return nil
}

// refreshCapabilities returns the advertised capability set, asking for it
// explicitly when the greeting carried none.
func refreshCapabilities(ctx context.Context, client *imapclient.Client) (imap.CapSet, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	caps := client.Caps()
	if len(caps) > 0 {
		return caps, nil
	}
	got, err := client.Capability().Wait()
	if err != nil {
		return nil, err
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, ctxErr
	}
	return got, nil
}

// capNames lists the advertised capabilities in a stable order. Sorting matters
// because TestConnection reports them, and a set-ordered list would make the
// output of two identical runs differ.
func capNames(caps imap.CapSet) []string {
	out := make([]string, 0, len(caps))
	for c := range caps {
		out = append(out, string(c))
	}
	sort.Strings(out)
	return out
}

// authenticateIMAP performs the login-or-authenticate step chosen by pickAuth.
func authenticateIMAP(client *imapclient.Client, choice authChoice, caps imap.CapSet) error {
	if choice.LoginCommand {
		if caps.Has(imap.CapLoginDisabled) {
			return &protocolError{
				Kind:   kindPlainAuthRejected,
				Server: "LOGIN is disabled on this connection; the server expects STARTTLS or a SASL mechanism",
				Err:    errLoginDisabled,
			}
		}
		if err := client.Login(choice.User, choice.Secret).Wait(); err != nil {
			return authFailure(err)
		}
		return nil
	}
	saslClient, ok := newSASLClient(choice)
	if !ok {
		return classifyAuthNegotiation(errNoAuthMechanism)
	}
	if err := client.Authenticate(saslClient); err != nil {
		return authFailure(err)
	}
	return nil
}

// errLoginDisabled marks the "server advertises LOGINDISABLED" configuration
// problem.
var errLoginDisabled = errors.New("imapsmtp: LOGIN command disabled by server")

// authFailure keeps a rejected login a distinct, redacted error. The library's
// text is the server's NO/BAD response, which occasionally repeats the submitted
// user name; it never contains the password, but redaction is cheap and this is
// the one message an operator is most likely to paste into a chat.
func authFailure(err error) error {
	var imapErr *imap.Error
	if errors.As(err, &imapErr) && imapErr.Type == imap.StatusResponseTypeBad {
		return &protocolError{Kind: kindProtocol, Server: redact(imapErr.Text), Err: err}
	}
	return &protocolError{Kind: kindAuth, Server: redact(err.Error()), Err: err}
}

// classifyIMAPFailure is the transport boundary for IMAP errors: it translates
// the library's own error types into protocolError and then classifies, so every
// failure that leaves this file is an email.ConnectionError.
func classifyIMAPFailure(err error, mailbox string) error {
	return classifyTransportError(translateIMAPRefusal(err), mailbox)
}

// translateIMAPRefusal turns a server refusal the library reports as *imap.Error
// into the protocol-neutral kind the classifier reads.
//
// This translation is what the classifier's documented behaviour depends on.
// Without it, a "NO [NONEXISTENT] No such mailbox" answer — the single most
// common mailbox misconfiguration there is, and the reason Gmail's All Mail has
// to be enabled by hand — fell through to server_unreachable and told the
// operator to check their network.
func translateIMAPRefusal(err error) error {
	if err == nil {
		return nil
	}
	// authFailure already produced the specific kind; re-reading the wrapped
	// *imap.Error would downgrade a rejected password to a transient refusal.
	var refusal *protocolError
	if errors.As(err, &refusal) {
		return err
	}
	var imapErr *imap.Error
	if !errors.As(err, &imapErr) {
		return err
	}
	kind := kindUnavailable
	switch {
	case imapErr.Code == imap.ResponseCodeNonExistent:
		kind = kindMailboxNotFound
	case imapErr.Code == imap.ResponseCodePrivacyRequired:
		kind = kindPlainAuthRejected
	case imapErr.Type == imap.StatusResponseTypeBad:
		kind = kindProtocol
	}
	return &protocolError{Kind: kind, Server: imapErr.Text, Err: err}
}

// abort classifies a session-level error, giving cancellation priority: an
// abandoned request is not a mailbox fault.
func (s *imapClientSession) abort(err error) error {
	if err == nil {
		return nil
	}
	if ctxErr := s.ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	return classifyIMAPFailure(err, s.currentMailbox())
}

func (s *imapClientSession) currentMailbox() string {
	if s.mailbox != "" {
		return s.mailbox
	}
	return "INBOX"
}

func (s *imapClientSession) selectMailbox(name string) (mailboxState, error) {
	if err := s.ctx.Err(); err != nil {
		return mailboxState{}, err
	}
	s.mailbox = name
	data, err := s.client.Select(name, &imap.SelectOptions{ReadOnly: true}).Wait()
	if err != nil {
		return mailboxState{}, s.abort(err)
	}
	s.uidValidity = data.UIDValidity
	return mailboxState{
		Name:         name,
		NumMessages:  data.NumMessages,
		UIDNext:      uint32(data.UIDNext),
		UIDValidity:  data.UIDValidity,
		Flags:        flagNames(data.Flags),
		Capabilities: s.capNames,
	}, nil
}

func (s *imapClientSession) listMailboxes() ([]string, error) {
	if err := s.ctx.Err(); err != nil {
		return nil, err
	}
	list, err := s.client.List("", "*", nil).Collect()
	if err != nil {
		return nil, s.abort(err)
	}
	names := make([]string, 0, len(list))
	for _, item := range list {
		if item == nil || item.Mailbox == "" {
			continue
		}
		names = append(names, item.Mailbox)
	}
	return names, nil
}

// searchUIDs implements the incremental probe, UID SEARCH UID <from>:*.
//
// A range with an unset stop encodes as "n:*" in this library, which is exactly
// the RFC 9051 form. The result is returned as the server sent it, so the caller
// sorts and dedupes it: servers answer UID sets as compressed ranges, and after a
// COPYUID/APPENDUID race an answer can legitimately contain duplicates.
func (s *imapClientSession) searchUIDs(from uint32) ([]uint32, error) {
	if err := s.ctx.Err(); err != nil {
		return nil, err
	}
	// A UIDSet is a list of ranges, and a range with a zero Stop is written as
	// "n:*" by this library, which is the RFC 9051 form UID SEARCH expects.
	criteria := &imap.SearchCriteria{
		UID: []imap.UIDSet{{imap.UIDRange{Start: imap.UID(from)}}},
	}
	data, err := s.client.UIDSearch(criteria, nil).Wait()
	if err != nil {
		return nil, s.abort(err)
	}
	uids := data.AllUIDs()
	out := make([]uint32, 0, len(uids))
	for _, u := range uids {
		out = append(out, uint32(u))
	}
	return out, nil
}

// fetchMessages reads whole messages, or capped prefixes, without marking them
// read.
//
// Two details here are load-bearing. BODY.PEEK[] rather than BODY[] or RFC822,
// so reading a customer's mail never sets \Seen behind their back. And the body
// literal is streamed as it arrives instead of via FetchCommand.Collect, because
// Collect buffers the whole batch first: MaxMessageBytes times MaxSyncBatch is
// not a number worth holding in memory for a mailbox that happens to be full of
// large messages.
func (s *imapClientSession) fetchMessages(uids []uint32, maxBytes int64) ([]fetchedMessage, error) {
	if err := s.ctx.Err(); err != nil {
		return nil, err
	}
	if len(uids) == 0 {
		return nil, nil
	}

	set := imap.UIDSet{}
	for _, uid := range uids {
		set.AddNum(imap.UID(uid))
	}

	section := &imap.FetchItemBodySection{Peek: true}
	if maxBytes > 0 {
		section.Partial = &imap.SectionPartial{Offset: 0, Size: maxBytes}
	}
	options := &imap.FetchOptions{
		UID:          true,
		Flags:        true,
		Envelope:     true,
		InternalDate: true,
		RFC822Size:   true,
		BodySection:  []*imap.FetchItemBodySection{section},
	}

	msgs, err := s.readFetch(set, options, maxBytes)
	if err != nil && len(msgs) == 0 && maxBytes > 0 && serverRejectedPartialFetch(err) {
		// The server refused the byte-range form. Ask for the whole message
		// instead: it costs bandwidth, and it truncates nothing, so the caller
		// learns BodyTruncated=false rather than losing the message.
		full := &imap.FetchOptions{
			UID:          true,
			Flags:        true,
			Envelope:     true,
			InternalDate: true,
			RFC822Size:   true,
			BodySection:  []*imap.FetchItemBodySection{{Peek: true}},
		}
		return s.readFetch(set, full, 0)
	}
	return msgs, err
}

// serverRejectedPartialFetch reports whether a FETCH failure is plausibly about
// the <0:n> byte range rather than about the mailbox or the credentials. A BAD
// response, or a CLIENTBUG/PARSE code, is the server saying it could not
// understand the item; those are the only cases worth re-issuing for.
func serverRejectedPartialFetch(err error) bool {
	var imapErr *imap.Error
	if !errors.As(err, &imapErr) {
		return false
	}
	switch imapErr.Code {
	case imap.ResponseCodeClientBug, imap.ResponseCodeParse, imap.ResponseCodeCannot:
		return true
	}
	if imapErr.Type == imap.StatusResponseTypeBad {
		return true
	}
	return strings.Contains(strings.ToLower(imapErr.Text), "partial")
}

// readFetch runs one UID FETCH and returns every message that was received in
// full. A message whose literal was cut short is dropped rather than returned:
// half a body must never be stored as if it were the whole email.
func (s *imapClientSession) readFetch(set imap.UIDSet, options *imap.FetchOptions, maxBytes int64) ([]fetchedMessage, error) {
	cmd := s.client.Fetch(set, options)

	var (
		msgs    []fetchedMessage
		readErr error
	)
	for {
		data := cmd.Next()
		if data == nil {
			// Either the batch ended or the connection died; cmd.Close below is
			// what distinguishes the two.
			break
		}
		msg, err := s.readOne(data, maxBytes)
		if err != nil {
			readErr = err
			break
		}
		if msg.UID == 0 {
			// Without a UID there is no cursor position to record, so this
			// message cannot be safely stored.
			continue
		}
		msgs = append(msgs, msg)
	}

	closeErr := cmd.Close()
	if readErr != nil {
		return msgs, readErr
	}
	if closeErr != nil {
		return msgs, s.abort(closeErr)
	}
	return msgs, nil
}

// readOne drains one FETCH response into the transport-neutral shape.
func (s *imapClientSession) readOne(data *imapclient.FetchMessageData, maxBytes int64) (fetchedMessage, error) {
	msg := fetchedMessage{}
	seenBody := false
	for {
		item := data.Next()
		if item == nil {
			break
		}
		switch it := item.(type) {
		case imapclient.FetchItemDataUID:
			msg.UID = uint32(it.UID)
		case imapclient.FetchItemDataFlags:
			msg.Flags = flagNames(it.Flags)
		case imapclient.FetchItemDataInternalDate:
			msg.InternalDate = it.Time
		case imapclient.FetchItemDataRFC822Size:
			msg.Size = it.Size
		case imapclient.FetchItemDataEnvelope:
			msg.Envelope = convertEnvelope(it.Envelope)
		case imapclient.FetchItemDataBodySection:
			if seenBody {
				// A second section is not what was asked for; keep the first so a
				// server answering BODY[] plus BODY[HEADER] cannot overwrite the
				// full message with a header-only fragment.
				continue
			}
			seenBody = true
			if it.Literal == nil {
				continue
			}
			var reader io.Reader = it.Literal
			if maxBytes > 0 {
				reader = io.LimitReader(it.Literal, maxBytes)
			}
			body, err := io.ReadAll(reader)
			if err != nil {
				return fetchedMessage{}, s.abort(err)
			}
			msg.Body = body
			if maxBytes > 0 && int64(len(body)) >= maxBytes {
				msg.Truncated = true
			} else if msg.Size > 0 && int64(len(body)) < msgSizeFloor(msg.Size) {
				// The server said the message is bigger than what it sent, with no
				// byte range in play. Report it rather than pretend.
				msg.Truncated = true
			}
		default:
			// Unknown item, ignored: the library discards its literal when the
			// next item is requested.
		}
	}
	return msg, nil
}

// msgSizeFloor tolerates the small difference between RFC822.SIZE and the length
// of BODY[] that CRLF normalisation introduces, so a healthy message is never
// flagged as truncated.
func msgSizeFloor(size int64) int64 {
	if size > 4 {
		return size - 4
	}
	return 0
}

func flagNames(flags []imap.Flag) []string {
	if len(flags) == 0 {
		return nil
	}
	out := make([]string, 0, len(flags))
	for _, f := range flags {
		out = append(out, string(f))
	}
	return out
}

// convertEnvelope maps the server ENVELOPE onto the transport-neutral envelope.
//
// References is not part of an IMAP envelope, so it stays empty here; the
// message headers carry it whenever the body was readable, which is the normal
// path. This is the fallback for unreadable bodies, where a subject and a sender
// are better than nothing.
func convertEnvelope(e *imap.Envelope) *envelopeData {
	if e == nil {
		return nil
	}
	out := &envelopeData{
		Subject:   e.Subject,
		From:      convertAddresses(e.From),
		To:        convertAddresses(e.To),
		Cc:        convertAddresses(e.Cc),
		Date:      e.Date,
		MessageID: e.MessageID,
	}
	for _, irt := range e.InReplyTo {
		if id := normalizeMessageID(irt); id != "" {
			out.InReplyTo = append(out.InReplyTo, id)
		}
	}
	return out
}

func convertAddresses(in []imap.Address) []email.Mailbox {
	if len(in) == 0 {
		return nil
	}
	out := make([]email.Mailbox, 0, len(in))
	for i := range in {
		addr := in[i].Addr()
		if addr == "" {
			continue
		}
		out = append(out, email.Mailbox{Address: addr, DisplayName: in[i].Name})
	}
	return out
}

func (s *imapClientSession) unilateralCounts() unilateralStats {
	return unilateralStats{
		Exists:  s.counters.exists.Load(),
		Expunge: s.counters.expunge.Load(),
		Fetch:   s.counters.fetch.Load(),
		Mailbox: s.counters.mailbox.Load(),
	}
}

// close terminates the session. It is idempotent and always returns with the
// socket closed, so the library's reader goroutine cannot outlive it.
func (s *imapClientSession) close() error {
	s.stop()

	// LOGOUT is best-effort with a hard bound: a server that stops replying must
	// not delay teardown. The goroutine is one per session close and exits as
	// soon as the conn below is closed.
	done := make(chan struct{})
	go func() {
		defer close(done)
		logout := make(chan error, 1)
		go func() { logout <- s.client.Logout().Wait() }()
		timer := time.NewTimer(logoutTimeout)
		defer timer.Stop()
		select {
		case <-logout:
		case <-timer.C:
		}
		_ = s.client.Close()
	}()
	select {
	case <-done:
	case <-time.After(logoutTimeout + time.Second):
	}

	err := s.plain.Close()
	if err != nil && !errors.Is(err, net.ErrClosed) {
		return err
	}
	return nil
}

// unilateralCounters accumulates unsolicited responses. The IMAP library invokes
// handlers from its own reader goroutine while the sync loop reads the counters,
// so these are atomics rather than plain fields.
type unilateralCounters struct {
	exists  atomic.Uint32
	expunge atomic.Uint32
	fetch   atomic.Uint32
	mailbox atomic.Uint32
}

// smtpClientConn implements smtpConn over the emersion SMTP client.
type smtpClientConn struct {
	client *smtp.Client
	plain  net.Conn
	stop   func()
	ctx    context.Context
}

var _ smtpConn = (*smtpClientConn)(nil)

func (d *emersionDialer) dialSMTP(ctx context.Context, acct email.Account, settings AccountSettings, creds email.Credentials, limits email.Limits) (smtpConn, error) {
	plain, err := dialTCP(ctx, settings.SMTPHost, settings.SMTPPort, limits.DialTimeout)
	if err != nil {
		return nil, classifyTransportError(err, settings.Mailbox)
	}
	stop := watchContext(ctx, plain)
	// fail is the SMTP half of the rule stated in dialIMAP: a submission that
	// never got as far as MAIL FROM is reported as a classified connection
	// problem, and Send turns that into SendStateUnknown with a reason.
	fail := func(cause error) (smtpConn, error) {
		stop()
		_ = plain.Close()
		return nil, classifyTransportError(cause, settings.Mailbox)
	}

	var (
		client *smtp.Client
		mine   error
	)
	// silenceBudget bounds every read the library makes, re-armed by each
	// operation, so a peer that accepts TCP and then says nothing cannot hold a
	// submission longer than the configured budget. It has to be the conn itself
	// because NewClientStartTLS sends its greeting before CommandTimeout can be
	// set on the client, and the library default for that greeting is five
	// minutes.
	silenceBudget := func(conn net.Conn) net.Conn {
		return idleDeadlineConn{Conn: conn, idle: limits.SendTimeout}
	}
	switch settings.SMTPTLS {
	case TLSModeImplicit:
		cfg, cfgErr := tlsConfig(settings.SMTPHost, d.rootCAs)
		if cfgErr != nil {
			return fail(cfgErr)
		}
		secure, hsErr := handshake(ctx, plain, cfg, limits.DialTimeout, plain.RemoteAddr().String())
		if hsErr != nil {
			return fail(hsErr)
		}
		client = smtp.NewClient(silenceBudget(secure))
	case TLSModeStartTLS:
		cfg, cfgErr := tlsConfig(settings.SMTPHost, d.rootCAs)
		if cfgErr != nil {
			return fail(cfgErr)
		}
		// NewClientStartTLS greets, checks the advertisement and upgrades, and
		// fails if STARTTLS is not offered. There is no cleartext continuation.
		client, mine = smtp.NewClientStartTLS(silenceBudget(plain), cfg)
	default:
		client = smtp.NewClient(silenceBudget(plain))
	}
	if mine != nil {
		if client != nil {
			client.Close()
		}
		return fail(classifySMTPStartTLSError(mine, settings))
	}

	// The library defaults to 5 and 12 minutes. Both exceed any configured
	// submission budget, and a submission that outlives its caller's context is
	// a leaked goroutine, so the configured value wins here.
	client.CommandTimeout = limits.SendTimeout
	client.SubmissionTimeout = limits.SendTimeout

	if err := client.Hello(hostnameForEHLO()); err != nil {
		client.Close()
		return fail(err)
	}

	mechs := smtpAuthMechs(client)
	choice, err := smtpAuth(mechs, smtpUser(acct, settings, creds), creds)
	if err != nil {
		client.Close()
		return fail(classifyAuthNegotiation(err))
	}
	saslClient, ok := newSASLClient(choice)
	if !ok {
		client.Close()
		return fail(classifyAuthNegotiation(errNoAuthMechanism))
	}
	if err := client.Auth(saslClient); err != nil {
		client.Close()
		return fail(&protocolError{Kind: kindAuth, Server: redact(err.Error()), Err: err})
	}

	return &smtpClientConn{client: client, plain: plain, stop: stop, ctx: ctx}, nil
}

// classifySMTPStartTLSError names the "this port does not offer STARTTLS"
// mistake, which is the most common account-setup error: starttls pointed at a
// plain port, or at a server that has TLS from the first byte and therefore
// never advertises the command. A port that expects implicit TLS does not reach
// this classifier — the greeting is what fails there, and it is reported as the
// timeout or closed connection that it is.
func classifySMTPStartTLSError(err error, settings AccountSettings) error {
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "starttls") {
		return connectionProblem(email.ProblemTLS,
			fmt.Sprintf("smtp_tls=starttls requires the server at %s:%d to advertise STARTTLS, and it does not. "+
				"If this is an implicit-TLS port (465), set smtp_tls=implicit.",
				settings.SMTPHost, settings.SMTPPort), err)
	}
	return err
}

// smtpAuthMechs reads the EHLO AUTH parameter, whose value is already a list of
// mechanism names, and returns them ready for pickAuth. No capability parsing
// happens here: an endpoint that advertises no AUTH parameter returns nil, which
// is the "nothing advertised" case pickAuth reports rather than attempts.
func smtpAuthMechs(client *smtp.Client) []string {
	if ok, params := client.Extension("AUTH"); ok {
		return strings.Fields(params)
	}
	return nil
}

// hostnameForEHLO returns the EHLO argument. RFC 5321 wants the client's own
// fully-qualified domain name; the process hostname is what is available here,
// and no domain suffix is invented, because inventing one can be worse than a
// bare name on relays that check it.
func hostnameForEHLO() string {
	if name, err := os.Hostname(); err == nil && name != "" {
		return name
	}
	return "localhost"
}

// extension adapts the library's (ok, param) order to the seam's (param, ok).
func (c *smtpClientConn) extension(key string) (string, bool) {
	ok, param := c.client.Extension(strings.ToUpper(key))
	return param, ok
}

// submit performs MAIL FROM, RCPT TO and DATA and reports how far the exchange
// got.
//
// The stage is the entire point of this method. classifySubmission decides what
// may be claimed about delivery, and a claim can only rest on evidence; evidence
// stops where the connection does. Once the server has granted DATA and the body
// has started flowing, nothing on this side can prove the message was not
// accepted, so those failures are recorded as body-transferred and mapped to
// SendStateUnknown, never to a rejection.
//
// It never retries: a retry of a message whose acceptance is unknown is how
// duplicate mail to a customer happens.
func (c *smtpClientConn) submit(req submissionRequest) submissionOutcome {
	if err := c.ctx.Err(); err != nil {
		return submissionOutcome{Stage: stageNotConnected, Detail: errorDetail(err), Err: err}
	}

	mailOpts := &smtp.MailOptions{}
	if req.Size > 0 {
		if _, ok := c.extension("SIZE"); ok {
			mailOpts.Size = req.Size
		}
	}
	if err := c.client.Mail(req.From, mailOpts); err != nil {
		code, detail := smtpReply(err)
		if code != 0 {
			return submissionOutcome{Stage: stageMailRejected, Code: code, Detail: detail, Err: err}
		}
		return submissionOutcome{Stage: stageNotConnected, Detail: errorDetail(err), Err: c.wrap(err)}
	}

	for _, to := range req.To {
		if err := c.client.Rcpt(to, nil); err != nil {
			code, detail := smtpReply(err)
			if code != 0 {
				return submissionOutcome{Stage: stageRcptRejected, Code: code, Detail: detail, Err: err}
			}
			return submissionOutcome{Stage: stageMailRejected, Detail: errorDetail(err), Err: c.wrap(err)}
		}
	}

	dataCmd, err := c.client.Data()
	if err != nil {
		code, detail := smtpReply(err)
		if code != 0 {
			return submissionOutcome{Stage: stageMailRejected, Code: code, Detail: detail, Err: err}
		}
		return submissionOutcome{Stage: stageMailRejected, Detail: errorDetail(err), Err: c.wrap(err)}
	}

	// The transaction is open from here on.
	if _, err := dataCmd.Write(req.Body); err != nil {
		return submissionOutcome{Stage: stageDataGranted, Detail: errorDetail(err), Err: c.wrap(err)}
	}
	resp, err := dataCmd.CloseWithResponse()
	if err != nil {
		var smtpErr *smtp.SMTPError
		if errors.As(err, &smtpErr) {
			return submissionOutcome{Stage: stageReplyReceived, Code: smtpErr.Code, Detail: redact(smtpErr.Message), Err: err}
		}
		// No protocol reply: the connection died between the terminating dot and
		// the response. Whether the relay queued the message is unknowable.
		return submissionOutcome{Stage: stageBodyTransferred, Detail: errorDetail(err), Err: c.wrap(err)}
	}
	return submissionOutcome{Stage: stageReplyReceived, Code: 250, Detail: resp.StatusText}
}

// wrap turns a transport failure into the context error when the caller
// cancelled, so an abandoned send is never reported as a server fault.
func (c *smtpClientConn) wrap(err error) error {
	if ctxErr := c.ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	return err
}

// smtpReply extracts the numeric reply code from a library error, returning 0
// when the failure was not a protocol reply at all.
func smtpReply(err error) (int, string) {
	var smtpErr *smtp.SMTPError
	if errors.As(err, &smtpErr) {
		return smtpErr.Code, redact(smtpErr.Message)
	}
	return 0, ""
}

// close terminates the submission session, bounded by logoutTimeout.
func (c *smtpClientConn) close() error {
	c.stop()
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = c.client.Quit()
		_ = c.client.Close()
	}()
	select {
	case <-done:
	case <-time.After(logoutTimeout):
	}
	if err := c.plain.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
		return err
	}
	return nil
}
