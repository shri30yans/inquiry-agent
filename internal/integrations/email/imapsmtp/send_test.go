package imapsmtp

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/integrations/email"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/clock"
)

// scriptedConn is the SMTP half of the transport seam: it records the envelope
// it was handed and replays a prepared outcome, so the delivery decision can be
// tested for every stage a real relay can stop at.
type scriptedConn struct {
	exts     map[string]string
	outcomes []submissionOutcome
	Requests []submissionRequest
	closed   int
}

func (c *scriptedConn) extension(key string) (string, bool) {
	v, ok := c.exts[key]
	return v, ok
}

func (c *scriptedConn) submit(req submissionRequest) submissionOutcome {
	c.Requests = append(c.Requests, req)
	out := submissionOutcome{Stage: stageReplyReceived, Code: 250, Detail: "ok"}
	if len(c.outcomes) > 0 {
		out = c.outcomes[0]
		c.outcomes = c.outcomes[1:]
	}
	return out
}

func (c *scriptedConn) close() error {
	c.closed++
	return nil
}

func accepted() []submissionOutcome {
	return []submissionOutcome{{Stage: stageReplyReceived, Code: 250, Detail: "Queued for delivery"}}
}

func sendOne(t *testing.T, conn *scriptedConn, msg email.OutboundMessage, deps email.Deps) (email.SendResult, []submissionRequest, error) {
	t.Helper()
	if deps.Clock == nil {
		deps.Clock = clock.NewFake(time.Date(2026, 1, 5, 12, 0, 0, 0, time.UTC))
	}
	d := &scriptedDialer{conn: conn}
	a := NewWithDialer(deps, d)
	res, err := a.Send(context.Background(), syncAccount(), syncCredentials(), msg)
	return res, conn.Requests, err
}

func basicMessage() email.OutboundMessage {
	return email.OutboundMessage{
		To:       []email.Mailbox{{DisplayName: "Customer", Address: "cust@example.test"}},
		Subject:  "Your invoice",
		TextBody: "Hello there.",
	}
}

func TestSendAcceptedByProvider(t *testing.T) {
	conn := &scriptedConn{outcomes: accepted()}
	res, reqs, err := sendOne(t, conn, basicMessage(), email.Deps{})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	if res.State != email.SendStateAcceptedByProvider || res.ProviderCode != 250 {
		t.Errorf("result = %+v", res)
	}
	if len(reqs) != 1 || reqs[0].From != "ops@example.test" || reqs[0].To[0] != "cust@example.test" {
		t.Fatalf("envelope = %+v", reqs)
	}
	if reqs[0].Size != int64(len(reqs[0].Body)) {
		t.Errorf("advertised size %d does not match the body", reqs[0].Size)
	}
	if !strings.Contains(string(reqs[0].Body), "Subject: Your invoice") {
		t.Errorf("subject missing from the serialized message:\n%s", reqs[0].Body)
	}
	if !strings.HasPrefix(res.ProviderMessageID, "<") || !strings.HasSuffix(res.ProviderMessageID, "@example.test>") {
		t.Errorf("message id = %q", res.ProviderMessageID)
	}
	if conn.closed != 1 {
		t.Errorf("connection closed %d times", conn.closed)
	}
}

// The state machine is the whole point of the contract: each stage a relay can
// stop at must map to the retry decision the caller is allowed to make.
func TestSubmissionStages(t *testing.T) {
	cases := []struct {
		name      string
		outcome   submissionOutcome
		wantState email.SendState
		wantCode  int
		wantErrIs error
	}{
		{
			name:      "accepted",
			outcome:   submissionOutcome{Stage: stageReplyReceived, Code: 250, Detail: "ok"},
			wantState: email.SendStateAcceptedByProvider,
			wantCode:  250,
		},
		{
			name:      "refused after data",
			outcome:   submissionOutcome{Stage: stageReplyReceived, Code: 552, Detail: "mailbox full"},
			wantState: email.SendStateRejected,
			wantCode:  552,
		},
		{
			name:      "sender refused",
			outcome:   submissionOutcome{Stage: stageMailRejected, Code: 553, Detail: "not allowed"},
			wantState: email.SendStateRejected,
			wantCode:  553,
		},
		{
			name:      "recipient refused",
			outcome:   submissionOutcome{Stage: stageRcptRejected, Code: 550, Detail: "no such user"},
			wantState: email.SendStateRejected,
			wantCode:  550,
		},
		{
			// The dot went out and the connection died. Nothing can say whether
			// the relay queued it, so the caller must reconcile before retrying.
			name:      "died after the body",
			outcome:   submissionOutcome{Stage: stageBodyTransferred, Detail: "connection reset"},
			wantState: email.SendStateUnknown,
			wantErrIs: email.ErrDeliveryUnknown,
		},
		{
			name:      "died during the body",
			outcome:   submissionOutcome{Stage: stageDataGranted, Detail: "broken pipe"},
			wantState: email.SendStateUnknown,
			wantErrIs: email.ErrDeliveryUnknown,
		},
		{
			name:      "never connected",
			outcome:   submissionOutcome{Stage: stageNotConnected, Err: errors.New("dial tcp: refused")},
			wantState: email.SendStateRejected,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			conn := &scriptedConn{outcomes: []submissionOutcome{c.outcome}}
			res, _, err := sendOne(t, conn, basicMessage(), email.Deps{})
			if res.State != c.wantState {
				t.Errorf("state = %s, want %s", res.State, c.wantState)
			}
			if res.ProviderCode != c.wantCode {
				t.Errorf("code = %d, want %d", res.ProviderCode, c.wantCode)
			}
			if c.wantErrIs != nil {
				if !errors.Is(err, c.wantErrIs) {
					t.Fatalf("want %v, got %v", c.wantErrIs, err)
				}
				// The identifier is what a later reconciliation searches the Sent
				// folder for, so it must survive an unknown outcome.
				if res.ProviderMessageID == "" {
					t.Error("unknown send lost the Message-ID needed to reconcile it")
				}
			} else if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestBccReachesTheEnvelopeOnly(t *testing.T) {
	msg := basicMessage()
	msg.Bcc = []email.Mailbox{{Address: "manager@example.test"}}
	msg.Cc = []email.Mailbox{{Address: "billing@example.test"}}

	conn := &scriptedConn{outcomes: accepted()}
	_, reqs, err := sendOne(t, conn, msg, email.Deps{})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	body := string(reqs[0].Body)
	if strings.Contains(body, "Bcc:") {
		t.Errorf("a hidden recipient leaked into the headers:\n%s", headersOf(body))
	}
	if !strings.Contains(body, "Cc: <billing@example.test>") {
		t.Errorf("Cc header missing:\n%s", headersOf(body))
	}
	if len(reqs[0].To) != 3 {
		t.Errorf("envelope recipients = %v, want To, Cc and Bcc", reqs[0].To)
	}
}

func TestReplyCarriesThreadingHeaders(t *testing.T) {
	msg := basicMessage()
	msg.InReplyTo = "<parent@customer.example>"
	msg.References = []string{"<root@customer.example>", "<parent@customer.example>"}

	conn := &scriptedConn{outcomes: accepted()}
	_, reqs, err := sendOne(t, conn, msg, email.Deps{})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	body := headersOf(string(reqs[0].Body))
	if !strings.Contains(body, "In-Reply-To: <parent@customer.example>") {
		t.Errorf("In-Reply-To wrong:\n%s", body)
	}
	if !strings.Contains(body, "References: <root@customer.example> <parent@customer.example>") {
		t.Errorf("References wrong:\n%s", body)
	}
}

func TestAlternativesAndAttachments(t *testing.T) {
	msg := basicMessage()
	msg.HTMLBody = "<p>Hello</p>"
	msg.AttachmentReader = func(context.Context) ([]email.AttachmentSource, error) {
		return []email.AttachmentSource{
			{
				Filename:    "invoice.txt",
				ContentType: "text/plain",
				Open:        func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader("amount due: 10")), nil },
			},
			{
				Filename:    "logo.png",
				ContentType: "image/png",
				Inline:      true,
				ContentID:   "logo1",
				Open:        func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader("binary")), nil },
			},
		}, nil
	}

	conn := &scriptedConn{outcomes: accepted()}
	_, reqs, err := sendOne(t, conn, msg, email.Deps{})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	body := string(reqs[0].Body)
	for _, want := range []string{
		"Content-Type: multipart/mixed",
		"multipart/alternative",
		"filename=invoice.txt",
		"Content-Id: <logo1>",
		"amount due: 10",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("MIME structure is missing %q\n%s", want, body)
		}
	}
}

func TestSendRejectsUnsafeInput(t *testing.T) {
	ok := func() email.Credentials { return syncCredentials() }
	_ = ok

	cases := []struct {
		name    string
		msg     email.OutboundMessage
		deps    email.Deps
		wantErr string
	}{
		{"no recipients", email.OutboundMessage{Subject: "x", TextBody: "y"}, email.Deps{}, "at least one To"},
		{"injected address", email.OutboundMessage{
			To:       []email.Mailbox{{Address: "cust@example.test\r\nBcc: victim@example.org"}},
			Subject:  "x",
			TextBody: "y",
		}, email.Deps{}, "not a valid RFC 5322 address"},
		{"hostile filename", basicMessage(), email.Deps{}, ""},
		{"oversized", email.OutboundMessage{
			To:       []email.Mailbox{{Address: "cust@example.test"}},
			TextBody: strings.Repeat("a", 5000),
		}, email.Deps{Limits: email.Limits{MaxSendBytes: 500}}, "over the"},
		{"too many attachments", func() email.OutboundMessage {
			m := basicMessage()
			m.AttachmentReader = func(context.Context) ([]email.AttachmentSource, error) {
				many := make([]email.AttachmentSource, 3)
				for i := range many {
					many[i] = email.AttachmentSource{Filename: "f.txt", ContentType: "text/plain",
						Open: func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader("x")), nil }}
				}
				return many, nil
			}
			return m
		}(), email.Deps{Limits: email.Limits{MaxAttachments: 2}}, "attachments over"},
		{"attachment over ceiling", func() email.OutboundMessage {
			m := basicMessage()
			m.AttachmentReader = func(context.Context) ([]email.AttachmentSource, error) {
				return []email.AttachmentSource{{Filename: "big.txt", ContentType: "text/plain",
					Open: func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader(strings.Repeat("y", 200))), nil }}}, nil
			}
			return m
		}(), email.Deps{Limits: email.Limits{MaxAttachmentBytes: 10}}, "over the 10 byte limit"},
		{"attachment open fails", func() email.OutboundMessage {
			m := basicMessage()
			m.AttachmentReader = func(context.Context) ([]email.AttachmentSource, error) {
				return []email.AttachmentSource{{Filename: "gone.txt",
					Open: func() (io.ReadCloser, error) { return nil, errors.New("storage: object missing") }}}, nil
			}
			return m
		}(), email.Deps{}, "open attachment"},
	}
	for _, c := range cases {
		if c.wantErr == "" {
			continue
		}
		t.Run(c.name, func(t *testing.T) {
			conn := &scriptedConn{outcomes: accepted()}
			_, _, err := sendOne(t, conn, c.msg, c.deps)
			if err == nil || !strings.Contains(err.Error(), c.wantErr) {
				t.Fatalf("error = %v, want it to mention %q", err, c.wantErr)
			}
			if len(conn.Requests) != 0 {
				t.Error("an invalid message was still submitted to the relay")
			}
		})
	}
}

func TestHostileFilenameCannotForgeAHeader(t *testing.T) {
	msg := basicMessage()
	msg.AttachmentReader = func(context.Context) ([]email.AttachmentSource, error) {
		return []email.AttachmentSource{{
			Filename:    `../../etc/passwd` + "\r\nX-Evil: yes",
			ContentType: "text/plain",
			Open:        func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader("data")), nil },
		}}, nil
	}
	conn := &scriptedConn{outcomes: accepted()}
	_, reqs, err := sendOne(t, conn, msg, email.Deps{})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	// The CR/LF is gone, so "X-Evil" survives only as text inside a quoted
	// filename: what must not happen is a second header line.
	if strings.Contains(string(reqs[0].Body), "\r\nX-Evil:") {
		t.Errorf("filename injected a header:\n%s", string(reqs[0].Body))
	}
	if strings.Contains(string(reqs[0].Body), "\r\n../") {
		t.Error("path traversal survived cleaning")
	}
}

func TestSendRefusesMissingConfiguration(t *testing.T) {
	cases := []struct {
		name    string
		mutate  func(*email.Account, *email.Credentials)
		wantErr string
	}{
		{"no smtp host", func(a *email.Account, _ *email.Credentials) {
			mutateAccountSettings(a, func(s *AccountSettings) { s.SMTPHost = "" })
		}, "smtp_host"},
		{"no credential", func(_ *email.Account, c *email.Credentials) { *c = email.Credentials{} }, "smtp"},
		{"bad settings", func(a *email.Account, _ *email.Credentials) {
			mutateAccountSettings(a, func(s *AccountSettings) { s.SMTPTLS = "sometimes" })
		}, "smtp_tls"},
		{"no account address", func(a *email.Account, _ *email.Credentials) { a.Address = "" }, "address is empty"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			acct, creds := syncAccount(), syncCredentials()
			c.mutate(&acct, &creds)
			conn := &scriptedConn{outcomes: accepted()}
			a := testAdapter(t, &scriptedDialer{conn: conn}, email.Deps{})
			_, err := a.Send(context.Background(), acct, creds, basicMessage())
			if err == nil || !strings.Contains(strings.ToLower(err.Error()), strings.ToLower(c.wantErr)) {
				t.Fatalf("error = %v, want it to mention %q", err, c.wantErr)
			}
			if len(conn.Requests) != 0 {
				t.Error("submitted despite invalid configuration")
			}
		})
	}
}

func TestDialFailureIsNotADeliveryFailure(t *testing.T) {
	d := &scriptedDialer{smtpErr: connectionProblem(email.ProblemUnreachable, "smtp refused", errors.New("connection refused"))}
	a := testAdapter(t, d, email.Deps{})
	res, err := a.Send(context.Background(), syncAccount(), syncCredentials(), basicMessage())
	if err == nil {
		t.Fatal("a dial failure swallowed")
	}
	if errors.Is(err, email.ErrDeliveryUnknown) {
		t.Error("a message that never reached a relay must not demand reconciliation")
	}
	if res.State != email.SendStateRejected {
		t.Errorf("state = %s", res.State)
	}
	if res.ProviderMessageID == "" {
		t.Error("the message id was not returned for the caller to store")
	}
}

func TestTwoSendsGetDistinctMessageIDs(t *testing.T) {
	frozen := clock.NewFake(time.Date(2026, 1, 5, 12, 0, 0, 0, time.UTC))
	conn := &scriptedConn{outcomes: append(accepted(), accepted()...)}
	a := testAdapter(t, conn.dialer(), email.Deps{Clock: frozen})

	first, err := a.Send(context.Background(), syncAccount(), syncCredentials(), basicMessage())
	if err != nil {
		t.Fatal(err)
	}
	second, err := a.Send(context.Background(), syncAccount(), syncCredentials(), basicMessage())
	if err != nil {
		t.Fatal(err)
	}
	if first.ProviderMessageID == second.ProviderMessageID {
		t.Fatalf("two sends at the same instant share %q", first.ProviderMessageID)
	}
}

func (c *scriptedConn) dialer() *scriptedDialer { return &scriptedDialer{conn: c} }

// headersOf returns only the header block, so an assertion cannot accidentally
// match a body or an attachment part.
func headersOf(body string) string {
	if i := strings.Index(body, "\r\n\r\n"); i >= 0 {
		return body[:i]
	}
	return body
}

func TestCleanFilename(t *testing.T) {
	cases := []struct{ in, want string }{
		{"invoice.pdf", "invoice.pdf"},
		{`C:\Users\me\report.docx`, "report.docx"},
		{"a/b/c.txt", "c.txt"},
		{"", "attachment"},
		{`"quoted".txt`, "quoted.txt"},
	}
	for _, c := range cases {
		if got := cleanFilename(c.in, ""); got != c.want {
			t.Errorf("cleanFilename(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	if got := cleanFilename(strings.Repeat("x", 300), ""); len(got) != 200 {
		t.Errorf("long filename clipped to %d", len(got))
	}
	if got := cleanFilename("", "image/png"); got != "attachment.png" {
		t.Errorf("type-derived fallback = %q", got)
	}
}

func TestEnvelopeRecipientsKeepsOrderAndDropsBlanks(t *testing.T) {
	got := envelopeRecipients(email.OutboundMessage{
		To:  []email.Mailbox{{Address: "a@e.test"}, {Address: "  "}},
		Cc:  []email.Mailbox{{Address: "b@e.test"}},
		Bcc: []email.Mailbox{{Address: "c@e.test"}},
	})
	want := []string{"a@e.test", "b@e.test", "c@e.test"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("recipients = %v, want %v", got, want)
	}
}
