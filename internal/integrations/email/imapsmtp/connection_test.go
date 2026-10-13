package imapsmtp

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/zyphrlabs/inquiry-agent/internal/integrations/email"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/clock"
)

// TestConnection is the one entry point an operator clicks when an account is
// broken, so its contract is asserted here: the whole path a sync takes gets
// probed (authenticate, LIST, SELECT), an empty mailbox is a working mailbox, a
// failure names the problem in terms the operator can act on, and the password it
// just failed to use never appears in the message.

func connectedSession() *scriptedSession {
	return &scriptedSession{state: mailboxState{Name: "INBOX", UIDValidity: 42, UIDNext: 1}}
}

func connectionAccount() email.Account {
	acct := syncAccount()
	mutateAccountSettings(&acct, func(s *AccountSettings) { s.Mailbox = "INBOX" })
	return acct
}

func problemOf(t *testing.T, err error) email.ConnectionError {
	t.Helper()
	var ce *email.ConnectionError
	if !errors.As(err, &ce) {
		t.Fatalf("err = %v (%T), want an *email.ConnectionError", err, err)
	}
	return *ce
}

func TestAdapterIdentityAndCapabilities(t *testing.T) {
	a := testAdapter(t, &scriptedDialer{session: connectedSession()}, email.Deps{})

	if a.Channel() != email.ChannelEmail {
		t.Errorf("Channel = %q, want %q", a.Channel(), email.ChannelEmail)
	}
	if a.Provider() != ProviderName {
		t.Errorf("Provider = %q, want %q", a.Provider(), ProviderName)
	}
	// The capability floor is a claim about this adapter, not a probe of the
	// server: Push=false keeps the scheduler polling, and a true here would stall
	// mail when an IDLE socket dropped.
	caps := a.Capabilities()
	if caps.Push || caps.ServerSideThreads || caps.ReadReceipts || caps.Templates {
		t.Errorf("capabilities overclaim: %+v", caps)
	}
	if !caps.ServerSideSearch || !caps.Attachments {
		t.Errorf("capabilities underclaim: %+v", caps)
	}
}

// TestNewIsTheProductionConstructor checks what email.ForProvider actually gets,
// which no seam test can show: the real dialer and the real clock, and a dialer
// that trusts the system store rather than a test authority.
func TestNewIsTheProductionConstructor(t *testing.T) {
	a := New(email.Deps{})

	d, ok := a.dial.(*emersionDialer)
	if !ok {
		t.Fatalf("dial = %T, want the real protocol dialer", a.dial)
	}
	// A non-nil pool would mean the production constructor trusts a test
	// authority, which is how a verification hole ships.
	if d.rootCAs != nil {
		t.Errorf("New installed a certificate authority of its own")
	}
	if _, ok := a.deps.Clock.(clock.Real); !ok {
		t.Errorf("Clock = %T, want the real clock", a.deps.Clock)
	}
	def := email.DefaultLimits()
	if a.deps.Limits != def {
		t.Errorf("Limits = %+v, want %+v", a.deps.Limits, def)
	}

	provider, err := email.ForProvider(ProviderName)
	if err != nil {
		t.Fatalf("ForProvider(%q): %v", ProviderName, err)
	}
	if provider.Channel() != email.ChannelEmail || provider.Provider() != ProviderName {
		t.Errorf("registered provider = %T %q/%q", provider, provider.Channel(), provider.Provider())
	}
}

func TestTestConnectionProbesInboxAndOutbox(t *testing.T) {
	sess := connectedSession()
	dialer := &scriptedDialer{session: sess}
	a := testAdapter(t, dialer, email.Deps{
		Credentials: email.CredentialResolverFunc(func(_ context.Context, acct email.Account) (email.Credentials, error) {
			if acct.ID != "acct-1" {
				t.Errorf("resolver got account %q", acct.ID)
			}
			return syncCredentials(), nil
		}),
	})

	if err := a.TestConnection(context.Background(), connectionAccount()); err != nil {
		t.Fatalf("TestConnection: %v", err)
	}
	if sess.lists != 1 || sess.selects != 1 {
		t.Errorf("probes: LIST %d, SELECT %d, want one of each", sess.lists, sess.selects)
	}
	if sess.closed != 1 {
		t.Errorf("session closed %d times, want 1", sess.closed)
	}
	if len(dialer.acctSeen) != 2 || dialer.conn.closed != 1 {
		t.Errorf("connection probes = %d dial calls and %d SMTP closes, want 2 and 1", len(dialer.acctSeen), dialer.conn.closed)
	}
}

func TestTestConnectionEmptyMailboxIsConnected(t *testing.T) {
	// An account with no mail is a working account. Reporting a failure here would
	// make operators change settings that are correct.
	sess := &scriptedSession{state: mailboxState{Name: "INBOX", UIDValidity: 42, NumMessages: 0}}
	a := testAdapter(t, &scriptedDialer{session: sess}, email.Deps{})
	if err := a.TestConnectionWithCredentials(context.Background(), connectionAccount(), syncCredentials()); err != nil {
		t.Fatalf("an empty mailbox reported as broken: %v", err)
	}
}

func TestTestConnectionClassifiesFailures(t *testing.T) {
	const secret = "hunter2-app-password"
	cases := []struct {
		name      string
		dialErr   error
		listErr   error
		selectErr error
		creds     email.Credentials
		want      email.ConnectionProblem
		wantText  string
	}{
		{
			name:     "server unreachable",
			dialErr:  connectionProblem(email.ProblemUnreachable, "no route to host", errors.New("no route to host")),
			want:     email.ProblemUnreachable,
			wantText: "no route to host",
		},
		{
			// A dial failure arrives already classified, because the transport layer
			// is the only place that knows what the server said. Re-wrapping it here
			// would lose that.
			name:     "dial refused before any folder was opened",
			dialErr:  connectionProblem(email.ProblemCredentials, "the server rejected these credentials", errors.New("NO login failed")),
			want:     email.ProblemCredentials,
			wantText: "the server rejected these credentials",
		},
		{
			name:     "LIST fails after authentication",
			listErr:  &protocolError{Kind: kindProtocol, Server: "LIST unsupported", Err: errors.New("bad command")},
			creds:    syncCredentials(),
			want:     email.ProblemProtocol,
			wantText: "not an IMAP or SMTP port",
		},
		{
			name:      "configured folder does not exist",
			selectErr: &protocolError{Kind: kindMailboxNotFound, Server: "NONEXISTENT", Err: errors.New("no such mailbox")},
			creds:     syncCredentials(),
			want:      email.ProblemMailboxNotFound,
			wantText:  "INBOX",
		},
		{
			// A rejected credential is the one message an operator pastes into a
			// ticket, and servers sometimes repeat what they were given. The advice
			// has to survive and the password must not.
			name:      "server repeats the password",
			selectErr: &protocolError{Kind: kindAuth, Server: "LOGIN failed password=" + secret, Err: errors.New("NO auth failed")},
			creds:     email.Credentials{Values: map[string]string{"imap_login": secret}},
			want:      email.ProblemCredentials,
			wantText:  "app password",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			sess := connectedSession()
			sess.listErr, sess.selectErr = c.listErr, c.selectErr
			d := &scriptedDialer{session: sess, dialErr: c.dialErr}
			a := testAdapter(t, d, email.Deps{})

			creds := c.creds
			if len(creds.Values) == 0 {
				creds = syncCredentials()
			}
			err := a.TestConnectionWithCredentials(context.Background(), connectionAccount(), creds)
			if err == nil {
				t.Fatal("TestConnection reported success through a failing session")
			}
			ce := problemOf(t, err)
			if ce.Problem != c.want {
				t.Errorf("problem = %q, want %q (%s)", ce.Problem, c.want, ce.Detail)
			}
			if c.wantText != "" && !strings.Contains(ce.Detail, c.wantText) {
				t.Errorf("detail = %q, want it to mention %q", ce.Detail, c.wantText)
			}
			if strings.Contains(err.Error(), secret) {
				t.Errorf("the error repeated the password: %v", err)
			}
			if c.dialErr == nil {
				// The session exists, so both probes ran and both got cleaned up. A
				// dial failure means there was never a session to close.
				if sess.lists == 0 {
					t.Error("LIST was skipped, so a relay that authenticates and refuses everything else would pass")
				}
				if sess.closed != 1 {
					t.Errorf("session closed %d times, want 1", sess.closed)
				}
			}
		})
	}
}

func TestTestConnectionRefusesIncompleteConfiguration(t *testing.T) {
	cases := []struct {
		name     string
		settings func(*email.Account)
		creds    email.Credentials
		wantText string
	}{
		{
			name:     "no imap host",
			settings: func(a *email.Account) { mutateAccountSettings(a, func(s *AccountSettings) { s.IMAPHost = "" }) },
			creds:    syncCredentials(),
			wantText: "imap_host",
		},
		{
			name:     "no imap secret",
			settings: func(*email.Account) {},
			creds:    email.Credentials{Values: map[string]string{"smtp_login": "outbound-only"}},
			wantText: "imap_login",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			acct := connectionAccount()
			c.settings(&acct)
			d := &scriptedDialer{session: connectedSession()}
			a := testAdapter(t, d, email.Deps{})

			err := a.TestConnectionWithCredentials(context.Background(), acct, c.creds)
			if err == nil {
				t.Fatal("want an error")
			}
			if ce := problemOf(t, err); ce.Problem != email.ProblemUnsupported {
				t.Errorf("problem = %q, want unsupported", ce.Problem)
			}
			if !strings.Contains(err.Error(), c.wantText) {
				t.Errorf("err = %v, want it to name %q", err, c.wantText)
			}
			// Nothing was dialled: a configuration error must not reach the network
			// with credentials in hand.
			if len(d.acctSeen) != 0 {
				t.Errorf("dialed %v despite an incomplete configuration", d.acctSeen)
			}
		})
	}
}

func TestTestConnectionWithoutCredentialResolver(t *testing.T) {
	// Provider.TestConnection reads the secret through Deps.Credentials. Built
	// without one, it must say so rather than dial anonymously and "succeed".
	a := testAdapter(t, &scriptedDialer{session: connectedSession()}, email.Deps{})
	err := a.TestConnection(context.Background(), connectionAccount())
	if err == nil {
		t.Fatal("want an error")
	}
	if ce := problemOf(t, err); ce.Problem != email.ProblemUnsupported {
		t.Errorf("problem = %q, want unsupported", ce.Problem)
	}

	resolverErr := errors.New("the decryption key for this workspace was rotated")
	a = testAdapter(t, &scriptedDialer{session: connectedSession()}, email.Deps{
		Credentials: email.CredentialResolverFunc(func(context.Context, email.Account) (email.Credentials, error) {
			return email.Credentials{}, resolverErr
		}),
	})
	err = a.TestConnection(context.Background(), connectionAccount())
	if err == nil {
		t.Fatal("want an error")
	}
	if !errors.Is(err, resolverErr) {
		t.Errorf("err = %v, want it to wrap the resolver failure", err)
	}
}

func TestTestConnectionRejectsUnparseableSettings(t *testing.T) {
	acct := connectionAccount()
	// 0 is "unset" and Normalized defaults it; a negative port is a value nobody
	// intended, so settings that cannot describe a socket must be refused before
	// anything is dialled.
	mutateAccountSettings(&acct, func(s *AccountSettings) { s.IMAPPort = -1 })
	a := testAdapter(t, &scriptedDialer{session: connectedSession()}, email.Deps{})
	err := a.TestConnectionWithCredentials(context.Background(), acct, syncCredentials())
	if err == nil {
		t.Fatal("want an error")
	}
	if ce := problemOf(t, err); ce.Problem != email.ProblemUnsupported {
		t.Errorf("problem = %q, want unsupported", ce.Problem)
	}
}

func TestLoginNamePrecedence(t *testing.T) {
	// Operators type the local part into a settings form and the provider wants the
	// full address, so the order is explicit credential, then settings, then the
	// mailbox address. One rule, used by both protocols.
	acct := connectionAccount()
	settings, err := DecodeSettings(acct.Settings)
	if err != nil {
		t.Fatalf("decode account settings: %v", err)
	}
	creds := email.Credentials{}

	if got := imapUser(acct, settings, creds); got != acct.Address {
		t.Errorf("imapUser fell through to %q, want the account address", got)
	}
	settings.IMAPUser = "settings-user"
	if got := imapUser(acct, settings, creds); got != "settings-user" {
		t.Errorf("imapUser = %q, want the settings name", got)
	}
	// imap_login is the password credential; it must never be used as the login name.
	creds.Values = map[string]string{"imap_login": "secret-password"}
	if got := imapUser(acct, settings, creds); got != "settings-user" {
		t.Errorf("imapUser = %q, want the settings name, never the password", got)
	}
	creds.Values = map[string]string{"imap_user": "explicit-user", "imap_login": "secret-password"}
	if got := imapUser(acct, settings, creds); got != "explicit-user" {
		t.Errorf("imapUser = %q, want the explicit credential name", got)
	}

	settings, err = DecodeSettings(acct.Settings)
	if err != nil {
		t.Fatalf("decode account settings: %v", err)
	}
	settings.SMTPUser = "smtp-settings"
	creds = email.Credentials{}
	if got := smtpUser(acct, settings, creds); got != "smtp-settings" {
		t.Errorf("smtpUser = %q, want the settings name", got)
	}
	creds.Values = map[string]string{"smtp_login": "secret-password"}
	if got := smtpUser(acct, settings, creds); got != "smtp-settings" {
		t.Errorf("smtpUser = %q, want the settings name, never the password", got)
	}
	creds.Values = map[string]string{"smtp_user": "smtp-explicit", "smtp_login": "secret-password"}
	if got := smtpUser(acct, settings, creds); got != "smtp-explicit" {
		t.Errorf("smtpUser = %q, want the explicit credential name", got)
	}

	empty := email.Account{}
	if got := imapUser(empty, AccountSettings{}, email.Credentials{}); got != "" {
		t.Errorf("imapUser with nothing set = %q, want empty", got)
	}
}
