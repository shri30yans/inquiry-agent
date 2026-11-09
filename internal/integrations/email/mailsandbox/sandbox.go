// Package mailsandbox is a loopback IMAP inbox and SMTP submission server for
// proving the email path end to end without a real mailbox. It is a development
// and test aid: it speaks cleartext, so it binds loopback only and the adapter
// accepts it only because the host is not a public provider.
package mailsandbox

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
	"github.com/emersion/go-sasl"
	"github.com/emersion/go-smtp"
)

const inbox = "INBOX"

// Sent is one message the SMTP side accepted, as the adapter submitted it.
type Sent struct {
	From string
	To   []string
	Raw  string
}

// Sandbox serves one mailbox. Deliver puts customer mail in its inbox; Sent
// reports what the application replied.
type Sandbox struct {
	Address  string
	Password string
	IMAPPort int
	SMTPPort int

	user      *imapmemserver.User
	imap      *imapserver.Server
	smtp      *smtp.Server
	listeners []net.Listener
	mu        sync.Mutex
	sent      []Sent
}

// Start binds both servers on ephemeral loopback ports.
func Start(address, password string) (*Sandbox, error) {
	s := &Sandbox{Address: address, Password: password}
	store := imapmemserver.New()
	s.user = imapmemserver.NewUser(address, password)
	if err := s.user.Create(inbox, nil); err != nil {
		return nil, fmt.Errorf("mailsandbox: create inbox: %w", err)
	}
	store.AddUser(s.user)
	s.imap = imapserver.New(&imapserver.Options{
		NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
			return store.NewSession(), nil, nil
		},
		Caps:         imap.CapSet{imap.CapIMAP4rev1: {}, imap.CapIMAP4rev2: {}},
		InsecureAuth: true,
	})
	s.smtp = smtp.NewServer(s)
	s.smtp.Domain = "localhost"
	s.smtp.AllowInsecureAuth = true
	var err error
	if s.IMAPPort, err = s.serve(s.imap.Serve); err != nil {
		return nil, err
	}
	if s.SMTPPort, err = s.serve(s.smtp.Serve); err != nil {
		_ = s.Close()
		return nil, err
	}
	return s, nil
}

func (s *Sandbox) serve(run func(net.Listener) error) (int, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, fmt.Errorf("mailsandbox: listen: %w", err)
	}
	s.listeners = append(s.listeners, ln)
	go func() { _ = run(ln) }()
	return ln.Addr().(*net.TCPAddr).Port, nil
}

// Close stops both servers.
func (s *Sandbox) Close() error {
	var errs []error
	errs = append(errs, s.imap.Close(), s.smtp.Close())
	for _, ln := range s.listeners {
		errs = append(errs, ln.Close())
	}
	return errors.Join(errs...)
}

// Message is a customer email to deliver.
type Message struct {
	ID      string // Message-ID without angle brackets
	From    string
	Subject string
	Body    string
	Date    time.Time
}

// Deliver appends a customer message to the inbox.
func (s *Sandbox) Deliver(m Message) error {
	if m.Date.IsZero() {
		m.Date = time.Now().UTC()
	}
	raw := strings.Join([]string{
		"From: " + m.From,
		"To: " + s.Address,
		"Subject: " + m.Subject,
		"Message-ID: <" + m.ID + ">",
		"Date: " + m.Date.Format(time.RFC1123Z),
		"MIME-Version: 1.0",
		"Content-Type: text/plain; charset=utf-8",
		"",
		m.Body,
		"",
	}, "\r\n")
	_, err := s.user.Append(inbox, literal{bytes.NewReader([]byte(raw))}, &imap.AppendOptions{Time: m.Date})
	return err
}

// Sent returns a copy of every message accepted over SMTP so far.
func (s *Sandbox) Sent() []Sent {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Sent(nil), s.sent...)
}

type literal struct{ *bytes.Reader }

func (l literal) Size() int64 { return int64(l.Reader.Len()) }

// NewSession implements smtp.Backend.
func (s *Sandbox) NewSession(*smtp.Conn) (smtp.Session, error) { return &session{box: s}, nil }

type session struct {
	box    *Sandbox
	authed bool
	cur    Sent
}

func (s *session) AuthMechanisms() []string { return []string{sasl.Plain} }

func (s *session) Auth(mech string) (sasl.Server, error) {
	if mech != sasl.Plain {
		return nil, smtp.ErrAuthUnsupported
	}
	return sasl.NewPlainServer(func(_, user, password string) error {
		if user != s.box.Address || password != s.box.Password {
			return smtp.ErrAuthFailed
		}
		s.authed = true
		return nil
	}), nil
}

func (s *session) Mail(from string, _ *smtp.MailOptions) error {
	if !s.authed {
		return smtp.ErrAuthRequired
	}
	s.cur.From = from
	return nil
}

func (s *session) Rcpt(to string, _ *smtp.RcptOptions) error {
	if !s.authed {
		return smtp.ErrAuthRequired
	}
	s.cur.To = append(s.cur.To, to)
	return nil
}

func (s *session) Data(r io.Reader) error {
	raw, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	s.cur.Raw = string(raw)
	s.box.mu.Lock()
	s.box.sent = append(s.box.sent, s.cur)
	s.box.mu.Unlock()
	return nil
}

func (s *session) Reset()        { s.cur = Sent{} }
func (s *session) Logout() error { return nil }
