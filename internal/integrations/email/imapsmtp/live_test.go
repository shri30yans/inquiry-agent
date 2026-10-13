package imapsmtp

// live_test.go is the only place emersion.go runs. The scripted seams in
// sync_test.go and send_test.go prove the cursor arithmetic and the
// delivery-state mapping; they cannot prove that dialTCP, the TLS handshake,
// authenticateIMAP, the UID FETCH of BODY.PEEK[] and an SMTP submission work
// against a peer that actually speaks the protocol.
//
// Both servers here are the real implementations — imapserver/imapmemserver and
// go-smtp's own server — listening on loopback behind an ephemeral self-signed
// certificate. That certificate is the reason emersionDialer.withRootCAs exists:
// the dialer keeps full chain and hostname verification on and trusts only this
// authority, so neither the tests nor production ever turn verification off.

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/textproto"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
	"github.com/emersion/go-sasl"
	"github.com/emersion/go-smtp"

	"github.com/zyphrlabs/inquiry-agent/internal/integrations/email"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/clock"
)

const (
	// liveHost is dialled by name so the client sends SNI and verifies a DNS name,
	// the way it does against a real mailbox. The listener binds loopback.
	liveHost = "localhost"
	// liveDomain is the mail domain the account sits in; the adapter takes the
	// host of its generated Message-ID values from it.
	liveDomain   = "imapsmtp.test"
	liveAddress  = "ops@" + liveDomain
	livePassword = "app-password-for-live-tests"
	liveMailbox  = "INBOX"
)

var liveNow = time.Date(2026, 1, 5, 12, 0, 0, 0, time.UTC)

// liveServers is one in-process mail environment: an IMAP folder and an SMTP
// submission endpoint behind the same certificate.
type liveServers struct {
	tlsMode  TLSMode
	imapPort int
	smtpPort int
	pool     *x509.CertPool
	mailbox  *imapmemserver.User
	sent     *capturedSubmissions
	// sessions, when set, wraps each live session to give it one behaviour a real
	// server may have and imapmemserver does not.
	sessions func(imapserver.SessionIMAP4rev2) imapserver.Session
}

func startLiveServers(t *testing.T, mode TLSMode) *liveServers {
	t.Helper()
	return startLiveServersWith(t, mode, nil)
}

// startLiveServersWith starts the pair with each IMAP session passed through
// wrap, which is how a test gets a server that behaves like a real-world one
// imapmemserver cannot be.
func startLiveServersWith(t *testing.T, mode TLSMode, wrap func(imapserver.SessionIMAP4rev2) imapserver.Session) *liveServers {
	t.Helper()

	serverTLS, pool := liveAuthority(t)
	s := &liveServers{tlsMode: mode, pool: pool, sent: new(capturedSubmissions), sessions: wrap}

	// Implicit TLS and STARTTLS differ only in whether the listener already
	// speaks TLS: with TLSConfig set, both servers advertise STARTTLS on a
	// cleartext socket and accept the upgrade. Nothing here enables cleartext
	// authentication, which is what the LOGINDISABLED test depends on.
	implicit := mode == TLSModeImplicit
	s.imapPort = serveIMAP(t, s, serverTLS, implicit)
	s.smtpPort = serveSMTP(t, s, serverTLS, implicit)
	return s
}

// serveIMAP starts the IMAP half and returns the port it listens on.
func serveIMAP(t *testing.T, s *liveServers, serverTLS *tls.Config, implicit bool) int {
	t.Helper()

	store := imapmemserver.New()
	user := imapmemserver.NewUser(liveAddress, livePassword)
	if err := user.Create(liveMailbox, nil); err != nil {
		t.Fatalf("create %s: %v", liveMailbox, err)
	}
	store.AddUser(user)
	s.mailbox = user

	srv := imapserver.New(&imapserver.Options{
		NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
			session := store.NewSession()
			if s.sessions == nil {
				return session, nil, nil
			}
			// The wrapper promises a rev2 session, so the store has to be one.
			rev2, ok := session.(imapserver.SessionIMAP4rev2)
			if !ok {
				return nil, nil, errors.New("live test: the memory store is not an IMAP4rev2 session")
			}
			return s.sessions(rev2), nil, nil
		},
		Caps:      imap.CapSet{imap.CapIMAP4rev1: {}, imap.CapIMAP4rev2: {}},
		TLSConfig: serverTLS,
	})
	ln := loopbackListener(t, serverTLS, implicit)
	serve(t, srv, ln)
	return ln.Addr().(*net.TCPAddr).Port
}

// serveSMTP starts the submission half and returns the port it listens on.
func serveSMTP(t *testing.T, s *liveServers, serverTLS *tls.Config, implicit bool) int {
	t.Helper()

	srv := smtp.NewServer(s.sent)
	srv.Domain = liveHost
	srv.TLSConfig = serverTLS
	// AllowInsecureAuth stays false: an endpoint that would authenticate a
	// cleartext client would let the tests below pass by accident.
	ln := loopbackListener(t, serverTLS, implicit)
	serve(t, srv, ln)
	return ln.Addr().(*net.TCPAddr).Port
}

// loopbackListener binds an ephemeral port on loopback, wrapping it in TLS when
// the protocol mode is implicit.
func loopbackListener(t *testing.T, serverTLS *tls.Config, wrapTLS bool) net.Listener {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	if wrapTLS {
		ln = tls.NewListener(ln, serverTLS)
	}
	t.Cleanup(func() { _ = ln.Close() })
	return ln
}

// liveProtocolServer is the shape both emersion servers happen to share, which
// is what lets one helper start and retire either protocol.
type liveProtocolServer interface {
	Serve(net.Listener) error
	Close() error
}

// serve runs one protocol server for the lifetime of the test. A Serve failure
// that is not the listener being closed is a harness bug, so it is reported
// rather than left to hang the client.
func serve(t *testing.T, srv liveProtocolServer, ln net.Listener) {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ln) }()
	t.Cleanup(func() {
		_ = srv.Close()
		_ = ln.Close()
		select {
		case err := <-done:
			if err != nil && !errors.Is(err, net.ErrClosed) {
				t.Errorf("live server exited: %v", err)
			}
		case <-time.After(5 * time.Second):
			t.Errorf("live server did not exit within 5s of Close")
		}
	})
}

// liveAuthority mints the one certificate both servers present, plus the pool
// that trusts it. It is a CA and a leaf at once, valid for localhost and
// loopback, and never leaves the process.
func liveAuthority(t *testing.T) (*tls.Config, *x509.CertPool) {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()),
		Subject:      pkix.Name{CommonName: "imapsmtp live test"},
		// Wall-clock, not liveNow: the fake clock stamps message headers, while
		// certificate validity is checked by crypto/tls against the real one.
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IsCA:                  true,
		DNSNames:              []string{liveHost},
		IPAddresses:           []net.IP{net.IPv4(127, 0, 0, 1), net.IPv6loopback},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("create certificate: %v", err)
	}
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatalf("parse certificate: %v", err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(leaf)

	return &tls.Config{
		Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key, Leaf: leaf}},
		MinVersion:   tls.VersionTLS12,
	}, pool
}

// account builds the channel_accounts row for this environment.
func (s *liveServers) account() email.Account {
	return email.Account{
		ID:          "acct-live",
		OrgID:       "org-live",
		Provider:    ProviderName,
		Address:     liveAddress,
		DisplayName: "Example Ops",
		Settings: rawSettings(AccountSettings{
			IMAPHost: liveHost,
			IMAPPort: s.imapPort,
			IMAPTLS:  s.tlsMode,
			SMTPHost: liveHost,
			SMTPPort: s.smtpPort,
			SMTPTLS:  s.tlsMode,
			Mailbox:  liveMailbox,
		}),
	}
}

// credentials is the decrypted channel_credentials for this environment.
func (s *liveServers) credentials() email.Credentials {
	return email.Credentials{Values: map[string]string{"imap_login": livePassword, "smtp_login": livePassword}}
}

// adapterFor wires the real dialer, trusting only the ephemeral authority. The
// production constructors never reach withRootCAs, so the pool is nil there and
// the system trust store is used.
func (s *liveServers) adapterFor(t *testing.T, limits email.Limits) *Adapter {
	t.Helper()
	deps := email.Deps{Limits: limits, Clock: clock.NewFake(liveNow)}
	return NewWithDialer(deps, (&emersionDialer{}).withRootCAs(s.pool))
}

// cleartextServers starts the same pair with no TLS on the server side at all:
// the listeners are plain sockets and neither server can offer STARTTLS.
// Requesting starttls against them is the account-setup mistake the classifier
// under test exists to name.
func cleartextServers(t *testing.T) *liveServers {
	t.Helper()
	s := &liveServers{tlsMode: TLSModeStartTLS, sent: new(capturedSubmissions)}
	s.imapPort = serveIMAP(t, s, nil, false)
	s.smtpPort = serveSMTP(t, s, nil, false)
	return s
}

// literal satisfies imap.LiteralReader by promotion: strings.Reader already has
// both Read and Size.
type literal struct{ *strings.Reader }

var _ imap.LiteralReader = literal{}

// refusePartialFetch answers any FETCH that asks for a byte range the way a
// server without that capability does: with a refusal. The embedded session is
// the real one, so framing, literals and the error translation the adapter has
// to cope with are all genuine.
type refusePartialFetch struct{ imapserver.SessionIMAP4rev2 }

func (s refusePartialFetch) Fetch(w *imapserver.FetchWriter, numSet imap.NumSet, options *imap.FetchOptions) error {
	for _, section := range options.BodySection {
		if section != nil && section.Partial != nil {
			return &imap.Error{
				Type: imap.StatusResponseTypeBad,
				Code: imap.ResponseCodeCannot,
				Text: "byte-range FETCH is not supported",
			}
		}
	}
	return s.SessionIMAP4rev2.Fetch(w, numSet, options)
}

// silentListener accepts TCP connections and never sends a byte, which is how a
// black-holed or mismatched port looks from the client side. It returns the port
// and closes everything on cleanup.
func silentListener(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	held := make(chan net.Conn, 16)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			held <- conn
		}
	}()
	t.Cleanup(func() {
		_ = ln.Close()
		<-done
		for {
			select {
			case conn := <-held:
				_ = conn.Close()
			default:
				return
			}
		}
	})
	return ln.Addr().(*net.TCPAddr).Port
}

// seed appends raw RFC 5322 messages into the live INBOX, which is how the
// server's own UIDNEXT, ENVELOPE and RFC822.SIZE values end up under test.
func (s *liveServers) seed(t *testing.T, raws ...string) {
	t.Helper()
	for _, raw := range raws {
		if _, err := s.mailbox.Append(liveMailbox, literal{strings.NewReader(raw)}, &imap.AppendOptions{}); err != nil {
			t.Fatalf("seed message: %v", err)
		}
	}
}

// rawMessage is a single-part text message. extraHeaders is inserted verbatim,
// because the live tests need to place In-Reply-To and References exactly.
func rawMessage(messageID, subject, extraHeaders, body string) string {
	return "Message-ID: <" + messageID + ">\r\n" +
		"From: Customer <cust@example.test>\r\n" +
		"To: " + liveAddress + "\r\n" +
		"Subject: " + subject + "\r\n" +
		"Date: Mon, 05 Jan 2026 10:00:00 +0000\r\n" +
		"MIME-Version: 1.0\r\n" +
		"Content-Type: text/plain; charset=utf-8\r\n" +
		extraHeaders +
		"\r\n" + body + "\r\n"
}

// rawAttachmentMessage is a multipart/mixed message with one base64 PDF part, so
// the attachment pipeline runs on bytes that came off a socket.
func rawAttachmentMessage(messageID string) string {
	return rawAttachmentMessages(messageID, `Content-Disposition: attachment; filename="statement.pdf"`)
}

// rawAttachmentMessages builds the same message with one PDF part per entry in
// attachments, each entry being the header lines that name the part — a
// filename, a Content-ID, or neither.
func rawAttachmentMessages(messageID string, attachments ...string) string {
	const boundary = "live.boundary"
	var b strings.Builder
	b.WriteString("Message-ID: <" + messageID + ">\r\n" +
		"From: Customer <cust@example.test>\r\n" +
		"To: " + liveAddress + "\r\n" +
		"Subject: Statement\r\n" +
		"Date: Mon, 05 Jan 2026 10:00:00 +0000\r\n" +
		"MIME-Version: 1.0\r\n" +
		"Content-Type: multipart/mixed; boundary=\"" + boundary + "\"\r\n" +
		"\r\n--" + boundary + "\r\n" +
		"Content-Type: text/plain; charset=utf-8\r\n" +
		"\r\nPlease see the statement.\r\n")
	for _, headers := range attachments {
		b.WriteString("--" + boundary + "\r\n" +
			"Content-Type: application/pdf\r\n" +
			headers + "\r\n" +
			"Content-Transfer-Encoding: base64\r\n" +
			"\r\ncGF5bWVudCBudW1iZXIgNDI=\r\n")
	}
	b.WriteString("--" + boundary + "--\r\n")
	return b.String()
}

// collectSink gathers what the adapter hands to the caller.
func collectSink(out *[]email.InboundMessage) email.MessageSink {
	return func(_ context.Context, msg email.InboundMessage) error {
		*out = append(*out, msg)
		return nil
	}
}

func TestLiveSyncReadsAndResumesAMailbox(t *testing.T) {
	srv := startLiveServers(t, TLSModeImplicit)
	srv.seed(t,
		rawMessage("first-1@sender.example.test", "Invoice 42 is overdue", "", "Hello, is this still outstanding?"),
		rawMessage("first-2@sender.example.test", "Re: Invoice 42 is overdue",
			"In-Reply-To: <first-1@sender.example.test>\r\nReferences: <first-1@sender.example.test>\r\n",
			"Yes, we will pay on Friday."),
		rawAttachmentMessage("first-3@sender.example.test"),
	)

	adapter := srv.adapterFor(t, email.Limits{})
	var got []email.InboundMessage
	res, err := adapter.InitialSync(context.Background(), srv.account(), srv.credentials(), 0, collectSink(&got))
	if err != nil {
		t.Fatalf("InitialSync: %v", err)
	}
	if res.Fetched != 3 || res.Created != 3 {
		t.Errorf("Fetched/Created = %d/%d, want 3/3", res.Fetched, res.Created)
	}
	if parseTestCursor(t, res.NewCursor).LastUID != 3 || parseTestCursor(t, res.NewCursor).UIDValidity == 0 {
		t.Errorf("cursor = %+v, want LastUID 3 with a real UIDVALIDITY", res.NewCursor)
	}
	if len(got) != 3 {
		t.Fatalf("sink received %d messages, want 3", len(got))
	}

	first := got[0]
	if first.Subject != "Invoice 42 is overdue" {
		t.Errorf("first subject = %q", first.Subject)
	}
	if first.InternetMessageID != "first-1@sender.example.test" {
		t.Errorf("InternetMessageID = %q", first.InternetMessageID)
	}
	if first.From.Address != "cust@example.test" || first.From.DisplayName != "Customer" {
		t.Errorf("From = %+v", first.From)
	}
	if !strings.Contains(first.TextBody, "still outstanding") {
		t.Errorf("TextBody = %q", first.TextBody)
	}
	if first.ProviderMessageID == "" || first.ParseNote != "" {
		t.Errorf("ProviderMessageID/ParseNote = %q / %q", first.ProviderMessageID, first.ParseNote)
	}
	if !strings.Contains(first.Headers["Date"], "2026") {
		t.Errorf("preserved headers = %v", first.Headers)
	}

	// Threading survives the wire: this is what links a customer's reply back to
	// the message the agent sent.
	if got[1].InReplyTo != "first-1@sender.example.test" {
		t.Errorf("InReplyTo = %q", got[1].InReplyTo)
	}
	if len(got[1].References) != 1 || got[1].References[0] != "first-1@sender.example.test" {
		t.Errorf("References = %v", got[1].References)
	}

	att := got[2].Attachments
	if len(att) != 1 {
		t.Fatalf("attachments = %d, want 1 (%s)", len(att), got[2].ParseNote)
	}
	if att[0].Filename != "statement.pdf" || att[0].ContentType != "application/pdf" {
		t.Errorf("attachment = %+v", att[0])
	}
	body, err := io.ReadAll(att[0].Content)
	if closeErr := att[0].Content.Close(); closeErr != nil {
		t.Errorf("close attachment: %v", closeErr)
	}
	if err != nil {
		t.Errorf("read attachment: %v", err)
	}
	if string(body) != "payment number 42" {
		t.Errorf("attachment bytes = %q", body)
	}

	// Nothing new since the cursor: the resume must not re-deliver.
	again := srv.adapterFor(t, email.Limits{})
	var more []email.InboundMessage
	res2, err := again.SyncSince(context.Background(), srv.account(), srv.credentials(), res.NewCursor, 0, collectSink(&more))
	if err != nil {
		t.Fatalf("SyncSince: %v", err)
	}
	if res2.Fetched != 0 || len(more) != 0 {
		t.Errorf("resume fetched %d messages, want 0", res2.Fetched)
	}
	if res2.NewCursor != res.NewCursor {
		t.Errorf("cursor moved on an empty resume: %+v -> %+v", res.NewCursor, res2.NewCursor)
	}

	// A message that arrives after the first run is the whole point of the
	// incremental path.
	srv.seed(t, rawMessage("later-4@sender.example.test", "Payment sent", "", "Done."))
	var after []email.InboundMessage
	res3, err := again.SyncSince(context.Background(), srv.account(), srv.credentials(), res2.NewCursor, 0, collectSink(&after))
	if err != nil {
		t.Fatalf("SyncSince after arrival: %v", err)
	}
	if res3.Fetched != 1 || res3.Created != 1 || parseTestCursor(t, res3.NewCursor).LastUID != 4 {
		t.Errorf("res3 = %+v", res3)
	}
	if len(after) != 1 || after[0].InternetMessageID != "later-4@sender.example.test" {
		t.Fatalf("incremental delivery = %+v", after)
	}

	// Re-reading from scratch against a sink that dedupes counts duplicates
	// instead of failing the run.
	dupSink := func(_ context.Context, _ email.InboundMessage) error { return email.ErrDuplicate }
	res4, err := srv.adapterFor(t, email.Limits{}).
		InitialSync(context.Background(), srv.account(), srv.credentials(), 0, dupSink)
	if err != nil {
		t.Fatalf("InitialSync with dedup sink: %v", err)
	}
	if res4.Fetched != 4 || res4.Duplicates != 4 || res4.Created != 0 {
		t.Errorf("res4 = %+v, want 4 fetched / 4 duplicates", res4)
	}
}

func TestLiveSyncCapsALargeMessageAtTheConfiguredCeiling(t *testing.T) {
	srv := startLiveServers(t, TLSModeImplicit)
	srv.seed(t, rawMessage("big-1@sender.example.test", "Long statement", "", strings.Repeat("A", 4000)))

	const ceiling = 600
	adapter := srv.adapterFor(t, email.Limits{MaxMessageBytes: ceiling})
	var got []email.InboundMessage
	res, err := adapter.InitialSync(context.Background(), srv.account(), srv.credentials(), 0, collectSink(&got))
	if err != nil {
		t.Fatalf("InitialSync: %v", err)
	}
	if res.Fetched != 1 || len(got) != 1 {
		t.Fatalf("fetched %d, want 1", res.Fetched)
	}
	msg := got[0]
	if !msg.BodyTruncated {
		t.Errorf("BodyTruncated = false, want true for a %d byte message at a %d byte ceiling", 4000, ceiling)
	}
	if msg.TruncatedAt != ceiling {
		t.Errorf("TruncatedAt = %d, want %d", msg.TruncatedAt, ceiling)
	}
	if !strings.Contains(msg.ParseNote, "capped") {
		t.Errorf("ParseNote = %q, want the cap explained", msg.ParseNote)
	}
	// Headers are what threading depends on, so they must survive a truncated
	// body.
	if msg.InternetMessageID != "big-1@sender.example.test" {
		t.Errorf("InternetMessageID after truncation = %q", msg.InternetMessageID)
	}
	if len(msg.TextBody) >= 4000 {
		t.Errorf("TextBody carried %d bytes, more than the ceiling allows", len(msg.TextBody))
	}
}

func TestLiveSyncRebuildsWhenTheFolderIsRecreated(t *testing.T) {
	srv := startLiveServers(t, TLSModeImplicit)
	srv.seed(t, rawMessage("old-1@sender.example.test", "Before", "", "older"))

	adapter := srv.adapterFor(t, email.Limits{})
	var first []email.InboundMessage
	res, err := adapter.InitialSync(context.Background(), srv.account(), srv.credentials(), 0, collectSink(&first))
	if err != nil {
		t.Fatalf("InitialSync: %v", err)
	}

	// Deleting and recreating the folder is exactly the event UIDVALIDITY exists
	// to detect: the new INBOX hands out the same UIDs for different messages.
	if err := srv.mailbox.Delete(liveMailbox); err != nil {
		t.Fatalf("delete INBOX: %v", err)
	}
	if err := srv.mailbox.Create(liveMailbox, nil); err != nil {
		t.Fatalf("recreate INBOX: %v", err)
	}
	srv.seed(t, rawMessage("new-1@sender.example.test", "After", "", "newer"))

	var second []email.InboundMessage
	res2, err := adapter.SyncSince(context.Background(), srv.account(), srv.credentials(), res.NewCursor, 0, collectSink(&second))
	if err != nil {
		t.Fatalf("SyncSince across UIDVALIDITY change: %v", err)
	}
	if !res2.CursorReset {
		t.Errorf("CursorReset = false, want true")
	}
	if res2.Rebuilt != 1 || res2.Fetched != 1 {
		t.Errorf("res2 = %+v, want one rebuilt message", res2)
	}
	if parseTestCursor(t, res2.NewCursor).UIDValidity == parseTestCursor(t, res.NewCursor).UIDValidity {
		t.Errorf("cursor still carries the old UIDVALIDITY %d", parseTestCursor(t, res.NewCursor).UIDValidity)
	}
	if len(second) != 1 || second[0].InternetMessageID != "new-1@sender.example.test" {
		t.Fatalf("rebuilt messages = %+v", second)
	}
}

func TestLiveConnectionProbeReportsWhatTheServerSaid(t *testing.T) {
	srv := startLiveServers(t, TLSModeImplicit)
	adapter := srv.adapterFor(t, email.Limits{})
	ctx := context.Background()

	// The happy path is the whole path: TCP, TLS, authenticate, LIST, SELECT.
	if err := adapter.TestConnectionWithCredentials(ctx, srv.account(), srv.credentials()); err != nil {
		t.Fatalf("TestConnection with valid settings: %v", err)
	}

	bad := srv.credentials()
	bad.Values["imap_login"] = "not-the-app-password"
	err := adapter.TestConnectionWithCredentials(ctx, srv.account(), bad)
	if connErr := connectionOf(t, err); connErr.Problem != email.ProblemCredentials {
		t.Errorf("wrong password: problem = %v (%v), want %v", connErr.Problem, err, email.ProblemCredentials)
	}
	if strings.Contains(err.Error(), bad.Values["imap_login"]) {
		t.Errorf("the rejected password reached the error text: %v", err)
	}

	missing := srv.account()
	mutateAccountSettings(&missing, func(s *AccountSettings) { s.Mailbox = "Archive/Missing" })
	err = adapter.TestConnectionWithCredentials(ctx, missing, srv.credentials())
	if connErr := connectionOf(t, err); connErr.Problem != email.ProblemMailboxNotFound {
		t.Errorf("absent folder: problem = %v (%v), want %v", connErr.Problem, err, email.ProblemMailboxNotFound)
	}
}

// connectionOf asserts an error is a classified connection problem and returns
// it. Every live failure path must be classified, because an unclassified error
// is what an operator sees as "unknown error".
func connectionOf(t *testing.T, err error) *email.ConnectionError {
	t.Helper()
	if err == nil {
		t.Fatalf("expected a connection error, got nil")
	}
	var connErr *email.ConnectionError
	if !errors.As(err, &connErr) {
		t.Fatalf("error is not a *email.ConnectionError: %T %v", err, err)
	}
	return connErr
}

func TestLiveCleartextLoginIsRefusedAndExplained(t *testing.T) {
	// The servers advertise STARTTLS but never allow authentication in the clear,
	// which is the configuration the adapter must classify rather than work
	// around: there is no plaintext fallback in this package.
	srv := startLiveServers(t, TLSModeStartTLS)
	adapter := srv.adapterFor(t, email.Limits{})
	ctx := context.Background()

	plain := srv.account()
	mutateAccountSettings(&plain, func(s *AccountSettings) { s.IMAPTLS = TLSModeNone })
	err := adapter.TestConnectionWithCredentials(ctx, plain, srv.credentials())
	connErr := connectionOf(t, err)
	if connErr.Problem != email.ProblemTLS {
		t.Errorf("imap_tls=none: problem = %v, want %v (%s)", connErr.Problem, email.ProblemTLS, connErr.Detail)
	}
	if !strings.Contains(connErr.Detail, "unencrypted") {
		t.Errorf("imap_tls=none detail = %q", connErr.Detail)
	}

	relay := srv.account()
	mutateAccountSettings(&relay, func(s *AccountSettings) { s.SMTPTLS = TLSModeNone })
	_, err = adapter.Send(ctx, relay, srv.credentials(), email.OutboundMessage{
		To:      []email.Mailbox{{Address: "cust@example.test"}},
		Subject: "Should not go",
	})
	if err == nil {
		t.Fatalf("Send over cleartext SMTP succeeded, want refusal")
	}
	if !strings.Contains(err.Error(), "no AUTH mechanisms") {
		t.Errorf("cleartext SMTP error = %v, want the relay-vs-submission explanation", err)
	}
	if n := len(srv.sent.all()); n != 0 {
		t.Errorf("the unauthenticated endpoint accepted %d message(s)", n)
	}
}

func TestLiveStartTLSAgainstAServerWithoutTLS(t *testing.T) {
	// starttls asked of a server that has no TLS at all. Both halves must say so
	// as a TLS configuration problem naming the setting to change, because the
	// alternative reading — "the server is unreachable" — sends the operator to
	// the network when the fix is in the account row.
	srv := cleartextServers(t)
	adapter := srv.adapterFor(t, email.Limits{})
	ctx := context.Background()

	connErr := connectionOf(t, adapter.TestConnectionWithCredentials(ctx, srv.account(), srv.credentials()))
	if connErr.Problem != email.ProblemTLS {
		t.Errorf("imap_tls=starttls on a plain port: problem = %v, want %v (%s)",
			connErr.Problem, email.ProblemTLS, connErr.Detail)
	}
	for _, want := range []string{"advertise STARTTLS", "imap_tls=implicit"} {
		if !strings.Contains(connErr.Detail, want) {
			t.Errorf("imap_tls=starttls detail = %q, want it to mention %q", connErr.Detail, want)
		}
	}

	res, err := adapter.Send(ctx, srv.account(), srv.credentials(), email.OutboundMessage{
		To:      []email.Mailbox{{Address: "cust@example.test"}},
		Subject: "Should not go",
	})
	if err == nil {
		t.Fatalf("Send to a plain port with smtp_tls=starttls succeeded, want refusal")
	}
	connErr = connectionOf(t, err)
	if connErr.Problem != email.ProblemTLS {
		t.Errorf("smtp_tls=starttls on a plain port: problem = %v, want %v (%s)",
			connErr.Problem, email.ProblemTLS, connErr.Detail)
	}
	if !strings.Contains(connErr.Detail, "smtp_tls=implicit") {
		t.Errorf("smtp_tls=starttls detail = %q, want it to name smtp_tls=implicit", connErr.Detail)
	}
	if res.State != email.SendStateRejected {
		t.Errorf("state = %v, want rejected: no transaction was ever opened", res.State)
	}
	if n := len(srv.sent.all()); n != 0 {
		t.Errorf("the plain endpoint accepted %d message(s)", n)
	}
}

func TestLiveStartTLSUpgradesAndCarriesMail(t *testing.T) {
	srv := startLiveServers(t, TLSModeStartTLS)
	srv.seed(t, rawMessage("starttls-1@sender.example.test", "Over STARTTLS", "", "upgraded"))

	adapter := srv.adapterFor(t, email.Limits{})
	var got []email.InboundMessage
	if _, err := adapter.InitialSync(context.Background(), srv.account(), srv.credentials(), 0, collectSink(&got)); err != nil {
		t.Fatalf("InitialSync over imap_tls=starttls: %v", err)
	}
	if len(got) != 1 || got[0].Subject != "Over STARTTLS" {
		t.Fatalf("synced over STARTTLS: %+v", got)
	}

	res, err := adapter.Send(context.Background(), srv.account(), srv.credentials(), email.OutboundMessage{
		To:       []email.Mailbox{{DisplayName: "Customer", Address: "cust@example.test"}},
		Subject:  "Reply over STARTTLS",
		TextBody: "upgraded both ways",
	})
	if err != nil {
		t.Fatalf("Send over smtp_tls=starttls: %v", err)
	}
	if res.State != email.SendStateAcceptedByProvider {
		t.Errorf("state = %v, want accepted", res.State)
	}
	if n := len(srv.sent.all()); n != 1 {
		t.Fatalf("server received %d submissions, want 1", n)
	}
}

func TestLiveSendDeliversWhatTheCallerAskedFor(t *testing.T) {
	srv := startLiveServers(t, TLSModeImplicit)
	adapter := srv.adapterFor(t, email.Limits{})

	const (
		customerID = "customer-1@sender.example.test"
		bccHidden  = "archive@" + liveDomain
	)
	res, err := adapter.Send(context.Background(), srv.account(), srv.credentials(), email.OutboundMessage{
		To:        []email.Mailbox{{DisplayName: "Customer", Address: "cust@example.test"}},
		Cc:        []email.Mailbox{{Address: "finance@example.test"}},
		Bcc:       []email.Mailbox{{Address: bccHidden}},
		Subject:   "Re: Invoice 42",
		TextBody:  "We have applied your payment.",
		HTMLBody:  "<p>We have applied your payment.</p>",
		InReplyTo: "<" + customerID + ">",
		References: []string{
			"<ancient-0@sender.example.test>",
		},
	})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	if res.State != email.SendStateAcceptedByProvider || res.ProviderCode != 250 {
		t.Errorf("result = %+v, want accepted with 250", res)
	}

	items := srv.sent.all()
	if len(items) != 1 {
		t.Fatalf("submissions = %d, want 1", len(items))
	}
	got := items[0]
	if got.from != liveAddress {
		t.Errorf("MAIL FROM = %q, want %q", got.from, liveAddress)
	}
	// The envelope carries every recipient, the headers carry none of the Bcc.
	if !strings.Contains(strings.Join(got.to, " "), bccHidden) {
		t.Errorf("RCPT TO list = %v, want the hidden recipient included", got.to)
	}
	if strings.Contains(got.body, bccHidden) {
		t.Errorf("a Bcc address leaked into the message headers:\n%s", got.body)
	}
	hdr := liveHeaders(t, got.body)
	for key, want := range map[string]string{
		"To":      `"Customer" <cust@example.test>`,
		"Cc":      `<finance@example.test>`,
		"Subject": "Re: Invoice 42",
		// The reply target goes in twice: once as the direct answer and once as
		// the tail of the thread, which buildReferences appends in caller order.
		"In-Reply-To": "<" + customerID + ">",
		"References":  "<ancient-0@sender.example.test> <" + customerID + ">",
		"Date":        "Mon, 05 Jan 2026 12:00:00 +0000",
	} {
		if got := hdr.Get(key); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}

	// The reply must thread back into the conversation it answers, which is the
	// claim the whole inbox UI rests on.
	msgID := hdr.Get("Message-Id")
	if !strings.HasPrefix(msgID, "<") || !strings.HasSuffix(msgID, "@"+liveDomain+">") {
		t.Errorf("Message-Id = %q, want a generated addr-spec ending in @%s", msgID, liveDomain)
	}

	// Round trip: hand the exact bytes the server accepted to a real IMAP folder
	// and read them back through the adapter. Anything malformed in the
	// serialization shows up as a parse note or a lost header.
	srv.seed(t, got.body)
	var synced []email.InboundMessage
	if _, err := adapter.InitialSync(context.Background(), srv.account(), srv.credentials(), 0, collectSink(&synced)); err != nil {
		t.Fatalf("InitialSync of the sent message: %v", err)
	}
	if len(synced) != 1 {
		t.Fatalf("synced %d messages, want the one we sent", len(synced))
	}
	back := synced[0]
	if back.ParseNote != "" {
		t.Errorf("the message we sent does not parse cleanly: %s", back.ParseNote)
	}
	if back.InternetMessageID != normalizeMessageID(res.ProviderMessageID) {
		t.Errorf("Message-ID changed in transit: sent %q, read back %q",
			res.ProviderMessageID, back.InternetMessageID)
	}
	if back.InReplyTo != customerID {
		t.Errorf("In-Reply-To read back as %q, want %q", back.InReplyTo, customerID)
	}
	if !strings.Contains(back.TextBody, "applied your payment") {
		t.Errorf("text body read back as %q", back.TextBody)
	}
	if !strings.Contains(back.HTMLBody, "applied your payment") {
		t.Errorf("html body read back as %q", back.HTMLBody)
	}
}

func TestLiveSendRefusedByTheServerIsNotClaimedAsDelivered(t *testing.T) {
	srv := startLiveServers(t, TLSModeImplicit)
	srv.sent.bounce("gone@" + liveDomain)
	adapter := srv.adapterFor(t, email.Limits{})

	res, err := adapter.Send(context.Background(), srv.account(), srv.credentials(), email.OutboundMessage{
		To:       []email.Mailbox{{Address: "gone@" + liveDomain}},
		Subject:  "Never arrives",
		TextBody: "hello",
	})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	if res.State != email.SendStateRejected {
		t.Errorf("state = %v, want rejected", res.State)
	}
	if res.ProviderCode != 550 {
		t.Errorf("ProviderCode = %d, want 550", res.ProviderCode)
	}
	if len(srv.sent.all()) != 0 {
		t.Errorf("a refused recipient still produced a message: %+v", srv.sent.all())
	}
}

func TestLiveSendNeverReachesARecipientWithoutAuthentication(t *testing.T) {
	srv := startLiveServers(t, TLSModeImplicit)
	adapter := srv.adapterFor(t, email.Limits{})

	bad := srv.credentials()
	bad.Values["smtp_login"] = "wrong-submission-password"
	res, err := adapter.Send(context.Background(), srv.account(), bad, email.OutboundMessage{
		To:       []email.Mailbox{{Address: "cust@example.test"}},
		Subject:  "Should never be queued",
		TextBody: "hello",
	})
	connErr := connectionOf(t, err)
	if connErr.Problem != email.ProblemCredentials {
		t.Errorf("problem = %v (%s), want %v", connErr.Problem, connErr.Detail, email.ProblemCredentials)
	}
	// No server ever received the message, so the caller may retry with
	// corrected credentials; the Unknown state is reserved for a send that got
	// as far as an open DATA transaction.
	if res.State != email.SendStateRejected {
		t.Errorf("state = %v, want rejected", res.State)
	}
	if len(srv.sent.all()) != 0 {
		t.Errorf("the server accepted mail from an unauthenticated session: %+v", srv.sent.all())
	}
}

func TestLiveSyncFallsBackWhenTheServerRefusesAPartialFetch(t *testing.T) {
	// MaxMessageBytes is asked for as a byte range, and plenty of real servers do
	// not implement ranged FETCH. Refusing the range may cost bandwidth; it must
	// not cost the message.
	srv := startLiveServersWith(t, TLSModeImplicit, func(s imapserver.SessionIMAP4rev2) imapserver.Session {
		return refusePartialFetch{s}
	})
	const tail = "only a whole-body FETCH reaches this part"
	srv.seed(t, rawMessage("partial-1@sender.example.test", "Long statement", "",
		strings.Repeat("filler ", 400)+tail))

	adapter := srv.adapterFor(t, email.Limits{MaxMessageBytes: 600})
	var got []email.InboundMessage
	res, err := adapter.InitialSync(context.Background(), srv.account(), srv.credentials(), 0, collectSink(&got))
	if err != nil {
		t.Fatalf("InitialSync against a server without ranged FETCH: %v", err)
	}
	if res.Fetched != 1 || res.Created != 1 {
		t.Errorf("Fetched/Created = %d/%d, want 1/1", res.Fetched, res.Created)
	}
	if len(got) != 1 {
		t.Fatalf("sink received %d messages", len(got))
	}
	if got[0].BodyTruncated {
		t.Errorf("BodyTruncated = true, want the fallback's complete body")
	}
	if !strings.Contains(got[0].TextBody, tail) {
		t.Errorf("text body lost its tail: %d bytes ending in %q", len(got[0].TextBody), got[0].TextBody[600:])
	}
}

func TestLiveSyncSanitizesAttachmentNamesFromTheWire(t *testing.T) {
	// A filename in a customer's email is attacker-controlled text that ends up
	// in a stored column and in a download header. The declared name is
	// sanitized exactly like the Content-ID fallback it shares a column with.
	srv := startLiveServers(t, TLSModeImplicit)
	srv.seed(t, rawAttachmentMessages("names-1@sender.example.test",
		`Content-Disposition: attachment; filename="../../etc/pa ss d.pdf"`,
		`Content-ID: <statement/../weird@sender.example.test>`,
		`Content-Disposition: attachment`,
	))

	adapter := srv.adapterFor(t, email.Limits{})
	var got []email.InboundMessage
	if _, err := adapter.InitialSync(context.Background(), srv.account(), srv.credentials(), 0, collectSink(&got)); err != nil {
		t.Fatalf("InitialSync: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("synced %d messages, want 1", len(got))
	}
	att := got[0].Attachments
	if len(att) != 3 {
		t.Fatalf("attachments = %d, want 3 (%s): %+v", len(att), got[0].ParseNote, att)
	}
	for i, a := range att {
		if strings.ContainsAny(a.Filename, `/\":;,<>`) || strings.ContainsAny(a.Filename, "\r\n\x00") {
			t.Errorf("attachment %d kept a name that breaks a path or a header: %q", i, a.Filename)
		}
	}
	// The name stays recognisable to the person reading the inbox.
	if !strings.HasSuffix(att[0].Filename, ".pdf") || !strings.Contains(att[0].Filename, "pa ss d") {
		t.Errorf("hostile filename was mangled past use: %q", att[0].Filename)
	}
	if !strings.HasPrefix(att[1].Filename, "unnamed-") {
		t.Errorf("Content-ID fallback = %q, want it derived from the CID", att[1].Filename)
	}
	if att[2].Filename != "unnamed" {
		t.Errorf("nameless, CID-less part = %q, want %q", att[2].Filename, "unnamed")
	}
}

func TestLiveSyncKeepsABytelessMessageVisible(t *testing.T) {
	// Some gateways deliver an empty literal. Losing it silently is worse than
	// storing a stub: the customer did send something, and the sync can always
	// key it by the provider ID it computed itself.
	srv := startLiveServers(t, TLSModeImplicit)
	srv.seed(t, "")

	adapter := srv.adapterFor(t, email.Limits{})
	var got []email.InboundMessage
	res, err := adapter.InitialSync(context.Background(), srv.account(), srv.credentials(), 0, collectSink(&got))
	if err != nil {
		t.Fatalf("InitialSync of an empty message: %v", err)
	}
	if res.Fetched != 1 || res.Created != 1 {
		t.Errorf("Fetched/Created = %d/%d, want the empty message counted, not skipped", res.Fetched, res.Created)
	}
	if len(got) != 1 {
		t.Fatalf("sink received %d messages, want 1", len(got))
	}
	msg := got[0]
	if msg.ProviderMessageID == "" {
		t.Errorf("ProviderMessageID = %q, want the UID-derived key even with no bytes to parse", msg.ProviderMessageID)
	}
	if msg.ParseNote == "" {
		t.Errorf("ParseNote is empty, want it to say what could not be read from %q", msg.Subject)
	}
	if msg.Subject != "" || msg.TextBody != "" {
		t.Errorf("a byteless message produced content: %+v", msg)
	}
}

func TestLiveSendCanceledAfterTheBodyLeftIsUnknown(t *testing.T) {
	// The server has every byte of the message and has not answered. Whether it
	// queued the mail is unknowable from here, and the one answer that must not
	// come back is "rejected", because that is what tells the caller to retry and
	// emails the customer twice.
	srv := startLiveServers(t, TLSModeImplicit)
	reached, release := srv.sent.holdAfterBody()
	t.Cleanup(func() {
		select {
		case <-release:
		default:
			close(release)
		}
	})
	adapter := srv.adapterFor(t, email.Limits{SendTimeout: 30 * time.Second})

	ctx, cancel := context.WithCancel(context.Background())
	type sendOutcome struct {
		res email.SendResult
		err error
	}
	done := make(chan sendOutcome, 1)
	go func() {
		res, err := adapter.Send(ctx, srv.account(), srv.credentials(), email.OutboundMessage{
			To:       []email.Mailbox{{Address: "cust@example.test"}},
			Subject:  "Canceled mid-delivery",
			TextBody: "the bytes are already gone",
		})
		done <- sendOutcome{res, err}
	}()

	select {
	case <-reached:
	case <-time.After(10 * time.Second):
		t.Fatal("the submission never reached the DATA body")
	}
	cancel()
	close(release)

	select {
	case got := <-done:
		if got.res.State != email.SendStateUnknown {
			t.Errorf("state = %v, want unknown: the relay holds the message and said nothing", got.res.State)
		}
		if !errors.Is(got.err, email.ErrDeliveryUnknown) {
			t.Errorf("err = %v, want it to be the reconcile-not-retry signal", got.err)
		}
		if got.res.ProviderCode != 0 {
			t.Errorf("ProviderCode = %d, want 0: no reply was ever parsed", got.res.ProviderCode)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Send did not return after its context was canceled")
	}
	// Reaching the stall already proved the point: the relay had read every byte
	// of the body and had not answered. A client that reports Rejected there is a
	// client that sends the customer the same mail twice.
}

func TestLiveStartTLSAtAnImplicitTLSPortFailsWithinTheBudget(t *testing.T) {
	// starttls pointed at an implicit-TLS port: the server waits for a TLS
	// handshake and the client waits for a cleartext greeting, so only a deadline
	// ends it. The configured budget must be what bounds that wait, not the
	// library's five-minute default.
	srv := startLiveServers(t, TLSModeImplicit)
	mismatch := srv.account()
	mutateAccountSettings(&mismatch, func(s *AccountSettings) { s.IMAPTLS = TLSModeStartTLS; s.SMTPTLS = TLSModeStartTLS })
	adapter := srv.adapterFor(t, email.Limits{ReadTimeout: time.Second, SendTimeout: time.Second})
	ctx := context.Background()

	start := time.Now()
	connErr := connectionOf(t, adapter.TestConnectionWithCredentials(ctx, mismatch, srv.credentials()))
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Errorf("the IMAP greeting wait took %s with a 1s silence budget", elapsed)
	}
	t.Logf("imap_tls=starttls at an implicit port: %v (%s)", connErr.Problem, connErr.Detail)

	start = time.Now()
	res, err := adapter.Send(ctx, mismatch, srv.credentials(), email.OutboundMessage{
		To:      []email.Mailbox{{Address: "cust@example.test"}},
		Subject: "Should not wait five minutes",
	})
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Errorf("the SMTP greeting ignored limits.SendTimeout and took %s", elapsed)
	}
	connErr = connectionOf(t, err)
	if connErr.Problem != email.ProblemTimeout {
		t.Errorf("smtp_tls=starttls at an implicit port: problem = %v (%s), want %v",
			connErr.Problem, connErr.Detail, email.ProblemTimeout)
	}
	if !strings.Contains(connErr.Detail, "deadline") {
		t.Errorf("detail = %q, want it to name the deadline that ran out", connErr.Detail)
	}
	if res.State != email.SendStateRejected {
		t.Errorf("state = %v, want rejected: EHLO never completed", res.State)
	}
	if n := len(srv.sent.all()); n != 0 {
		t.Errorf("the mismatched port accepted %d message(s)", n)
	}
}

func TestLiveImplicitTLSHandshakeToASilentPortTimesOut(t *testing.T) {
	// A port that accepts TCP and then says nothing. The handshake has to stop at
	// its own deadline and say which step ran out, because "unreachable" sends
	// the operator to the network when the answer is the timeout setting or the
	// wrong port.
	port := silentListener(t)
	srv := startLiveServers(t, TLSModeImplicit)
	srv.imapPort = port
	srv.smtpPort = port
	adapter := srv.adapterFor(t, email.Limits{DialTimeout: 300 * time.Millisecond})

	err := adapter.TestConnectionWithCredentials(context.Background(), srv.account(), srv.credentials())
	connErr := connectionOf(t, err)
	if connErr.Problem != email.ProblemTimeout {
		t.Errorf("problem = %v (%s), want %v", connErr.Problem, connErr.Detail, email.ProblemTimeout)
	}
	if !strings.Contains(connErr.Detail, "handshake") || !strings.Contains(connErr.Detail, "300ms") {
		t.Errorf("detail = %q, want it to name the handshake and its budget", connErr.Detail)
	}
}

// capturedSubmissions is the go-smtp backend for the live tests. It records each
// accepted transaction, refuses mail before authentication, and can bounce one
// address so the honest-delivery classification reads a real 5xx.
type capturedSubmissions struct {
	mu      sync.Mutex
	items   []capturedSubmission
	bounceR string
	// hold and parked arm the DATA stall; see holdAfterBody.
	hold   chan struct{}
	parked chan struct{}
}

// holdAfterBody arms the stall. Data signals parked once the body is read and
// waits on the returned release channel, so the test can cancel the submission
// at exactly the moment the relay has the message.
func (c *capturedSubmissions) holdAfterBody() (parked, release chan struct{}) {
	parked, release = make(chan struct{}), make(chan struct{})
	c.mu.Lock()
	c.hold, c.parked = release, parked
	c.mu.Unlock()
	return parked, release
}

// stallPoint is the current hold, if any.
func (c *capturedSubmissions) stallPoint() (hold, parked chan struct{}) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.hold, c.parked
}

type capturedSubmission struct {
	from string
	to   []string
	body string
}

func (c *capturedSubmissions) NewSession(*smtp.Conn) (smtp.Session, error) {
	return &liveSMTPSession{backend: c}, nil
}

func (c *capturedSubmissions) bounce(address string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.bounceR = address
}

func (c *capturedSubmissions) all() []capturedSubmission {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]capturedSubmission(nil), c.items...)
}

func (c *capturedSubmissions) record(item capturedSubmission) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.items = append(c.items, item)
}

func (c *capturedSubmissions) refuses(address string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.bounceR != "" && c.bounceR == address
}

type liveSMTPSession struct {
	backend       *capturedSubmissions
	authenticated bool
	from          string
	to            []string
}

var _ smtp.Session = (*liveSMTPSession)(nil)

func (s *liveSMTPSession) Reset() { s.from, s.to = "", nil }

func (s *liveSMTPSession) Logout() error { return nil }

func (s *liveSMTPSession) AuthMechanisms() []string { return []string{sasl.Plain} }

func (s *liveSMTPSession) Auth(mech string) (sasl.Server, error) {
	if mech != sasl.Plain {
		return nil, fmt.Errorf("imapsmtp live test: mechanism %q is not offered", mech)
	}
	return sasl.NewPlainServer(func(_, username, password string) error {
		if username != liveAddress || password != livePassword {
			return errors.New("invalid username or password")
		}
		s.authenticated = true
		return nil
	}), nil
}

func (s *liveSMTPSession) Mail(from string, _ *smtp.MailOptions) error {
	if !s.authenticated {
		return &smtp.SMTPError{Code: 503, EnhancedCode: smtp.EnhancedCode{5, 5, 1}, Message: "Authentication required"}
	}
	s.from = from
	return nil
}

func (s *liveSMTPSession) Rcpt(to string, _ *smtp.RcptOptions) error {
	if s.backend.refuses(to) {
		return &smtp.SMTPError{Code: 550, EnhancedCode: smtp.EnhancedCode{5, 1, 1}, Message: "User unknown"}
	}
	s.to = append(s.to, to)
	return nil
}

func (s *liveSMTPSession) Data(r io.Reader) error {
	buf, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	// The relay now has every byte. Parking here is the only honest way to make
	// the point that a delivery outcome cannot be known from this side.
	hold, parked := s.backend.stallPoint()
	if hold != nil {
		if parked != nil {
			close(parked)
		}
		<-hold
	}
	s.backend.record(capturedSubmission{
		from: s.from,
		to:   append([]string(nil), s.to...),
		body: string(buf),
	})
	return nil
}

// liveHeaders reads a serialized message's header block the way a receiving
// client would: keys are matched case-insensitively in their canonical spelling
// and values the serializer folded onto continuation lines are joined back into
// one value.
func liveHeaders(t *testing.T, body string) textproto.MIMEHeader {
	t.Helper()
	hdr, err := textproto.NewReader(bufio.NewReader(strings.NewReader(body))).ReadMIMEHeader()
	if err != nil {
		t.Fatalf("the submitted bytes are not a parseable message: %v\n%s", err, body)
	}
	return hdr
}
