package imapsmtp

import (
	"bytes"
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/zyphrlabs/inquiry-agent/internal/integrations/email"
)

// Authentication is where an account setup goes wrong most often and where a
// wrong guess costs the most: a bearer token must never be sent as a password, a
// mechanism the server did not advertise must never be attempted, and the
// diagnostics that explain the failure must not repeat the secret. All of it is
// decided by pure functions here, so none of it needs a server to prove.

const testSecret = "super-secret-app-password"

func passwordCreds() email.Credentials {
	return email.Credentials{Values: map[string]string{"imap_login": testSecret, "smtp_login": testSecret}}
}

func tokenCreds() email.Credentials {
	return email.Credentials{Values: map[string]string{"imap_oauth": "ya29.token", "smtp_oauth": "ya29.token"}}
}

func TestPickAuthMechanismSelection(t *testing.T) {
	cases := []struct {
		name      string
		mechs     []string
		creds     email.Credentials
		wantMech  string
		wantLogin bool // chosen via the IMAP LOGIN command rather than SASL
		wantErr   bool
	}{
		{
			name:     "token wins when the server speaks XOAUTH2",
			mechs:    []string{"PLAIN", "LOGIN", "XOAUTH2"},
			creds:    email.Credentials{Values: map[string]string{"imap_login": testSecret, "imap_oauth": "ya29.token"}},
			wantMech: mechXOAuth2,
		},
		{
			name:     "app password uses PLAIN",
			mechs:    []string{"PLAIN", "LOGIN"},
			creds:    passwordCreds(),
			wantMech: mechPlain,
		},
		{
			name:     "PLAIN is preferred over LOGIN",
			mechs:    []string{"LOGIN", "PLAIN"},
			creds:    passwordCreds(),
			wantMech: mechPlain,
		},
		{
			name:     "LOGIN is used when PLAIN is absent",
			mechs:    []string{"LOGIN"},
			creds:    passwordCreds(),
			wantMech: mechLogin,
		},
		{
			name:      "an empty IMAP advertisement falls back to the LOGIN command",
			creds:     passwordCreds(),
			wantMech:  mechLogin,
			wantLogin: true,
		},
		{
			// A token must never be transmitted through a password mechanism, so
			// there is nothing safe left to send.
			name:    "a token with no XOAUTH2 offered is refused",
			mechs:   []string{"PLAIN", "LOGIN"},
			creds:   tokenCreds(),
			wantErr: true,
		},
		{
			name:    "a token with no advertisement at all is refused",
			creds:   tokenCreds(),
			wantErr: true,
		},
		{
			name:     "token plus password with no XOAUTH2 uses the password",
			mechs:    []string{"PLAIN"},
			creds:    email.Credentials{Values: map[string]string{"imap_login": testSecret, "imap_oauth": "ya29.token"}},
			wantMech: mechPlain,
		},
		{
			name:    "an advertisement with nothing usable is refused",
			mechs:   []string{"CRAM-MD5", "GSSAPI"},
			creds:   passwordCreds(),
			wantErr: true,
		},
		{
			name:     "case in the advertisement is ignored",
			mechs:    []string{"plain", " login "},
			creds:    passwordCreds(),
			wantMech: mechPlain,
		},
		{
			name:    "no credential material at all is refused",
			mechs:   []string{"PLAIN"},
			creds:   email.Credentials{},
			wantErr: true,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := imapAuth(c.mechs, "user@example.test", c.creds)
			if c.wantErr {
				if err == nil {
					t.Fatalf("imapAuth chose %+v, want an error", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("imapAuth: %v", err)
			}
			if got.Mechanism != c.wantMech {
				t.Errorf("mechanism = %q, want %q", got.Mechanism, c.wantMech)
			}
			if got.LoginCommand != c.wantLogin {
				t.Errorf("LoginCommand = %v, want %v", got.LoginCommand, c.wantLogin)
			}
			if got.User != "user@example.test" {
				t.Errorf("user = %q", got.User)
			}
		})
	}
}

func TestPickAuthRequiresAUserName(t *testing.T) {
	if _, err := imapAuth([]string{"PLAIN"}, "", passwordCreds()); err == nil {
		t.Fatal("imapAuth accepted an empty user name")
	}
}

func TestCredentialErrorNamesTheStoredCredentialType(t *testing.T) {
	// An operator reads this message in a UI. It has to say what to set, using
	// the same vocabulary the database column does, without saying anything about
	// the value that is missing.
	_, err := imapAuth(nil, "u@example.test", email.Credentials{})
	if err == nil {
		t.Fatal("want an error")
	}
	if !strings.Contains(err.Error(), "imap_login") || !strings.Contains(err.Error(), "imap_oauth") {
		t.Errorf("imap error = %q, want it to name imap_login and imap_oauth", err)
	}
	if strings.Contains(err.Error(), testSecret) {
		t.Errorf("error repeats secret material: %q", err)
	}

	_, err = smtpAuth(nil, "u@example.test", email.Credentials{})
	if err == nil {
		t.Fatal("want an error")
	}
	if !strings.Contains(err.Error(), "smtp_login") || !strings.Contains(err.Error(), "smtp_oauth") {
		t.Errorf("smtp error = %q, want it to name smtp_login and smtp_oauth", err)
	}
}

func TestSMTPHasNoLoginCommandFallback(t *testing.T) {
	// RFC 3501 requires IMAP's LOGIN command even with nothing advertised; SMTP has
	// no equivalent, and authenticating to a relay that never offered AUTH produces
	// an error that blames the password instead of the port.
	got, err := smtpAuth(nil, "u@example.test", email.Credentials{Values: map[string]string{"smtp_login": testSecret}})
	if err == nil {
		t.Fatalf("smtpAuth chose %+v for a server advertising nothing, want an error", got)
	}
	if !errors.Is(err, errNoAuthMechanism) {
		t.Errorf("err = %v, want it to wrap errNoAuthMechanism", err)
	}
}

func TestMechanismsFromCapabilities(t *testing.T) {
	cases := []struct {
		name string
		in   []string
		want string
	}{
		// IMAP: one capability token per mechanism, in a list of other capabilities.
		{"imap tokens", []string{"AUTH=PLAIN", "AUTH=XOAUTH2", "IDLE"}, "PLAIN,XOAUTH2"},
		{"imap whole line", []string{"AUTH=PLAIN AUTH=XOAUTH2 LOGINDISABLED"}, "PLAIN,XOAUTH2"},
		{"case folded and deduped", []string{"auth=plain", "AUTH=PLAIN", "AUTH=XOAUTH2"}, "PLAIN,XOAUTH2"},
		// A whole EHLO keyword line, if a caller ever has one.
		{"smtp keyword line", []string{"AUTH PLAIN LOGIN XOAUTH2"}, "PLAIN,LOGIN,XOAUTH2"},
		{"smtp bare keyword", []string{"AUTH"}, ""},
		{"empty input", nil, ""},
		{"blank entries skipped", []string{"", "  ", "AUTH=PLAIN"}, "PLAIN"},
		{"empty AUTH= value dropped", []string{"AUTH="}, ""},
		// Mechanism names on their own are not capabilities, and guessing would
		// mean a list of IDLE-like tokens became "mechanisms". The SMTP path
		// therefore does not call this function.
		{"bare names are not capabilities", []string{"PLAIN", "IDLE"}, ""},
	}
	for _, c := range cases {
		got := strings.Join(mechanismsFromCapabilities(c.in), ",")
		if got != c.want {
			t.Errorf("%s: mechanismsFromCapabilities(%q) = %q, want %q", c.name, c.in, got, c.want)
		}
	}
}

func TestSMTPAuthWithSplitEHLONames(t *testing.T) {
	// The regression this guards: EHLO says "AUTH PLAIN", the parameter value
	// splits into ["PLAIN"], and routing those names through a capability parser
	// dropped them, so every submission endpoint looked like it supported no
	// authentication at all.
	choice, err := smtpAuth([]string{"PLAIN"}, "u@example.test",
		email.Credentials{Values: map[string]string{"smtp_login": testSecret}})
	if err != nil {
		t.Fatalf("smtpAuth: %v", err)
	}
	if choice.Mechanism != mechPlain {
		t.Errorf("mechanism = %q, want %q", choice.Mechanism, mechPlain)
	}
}

func TestMechanismOffered(t *testing.T) {
	cases := []struct {
		mechs   []string
		want    string
		offered bool
	}{
		{[]string{"PLAIN"}, mechPlain, true},
		{[]string{"plain"}, mechPlain, true},
		{[]string{"LOGIN PLAIN"}, mechPlain, true},
		{[]string{"  XOAUTH2  "}, mechXOAuth2, true},
		{[]string{"XOAUTH2", "PLAIN"}, mechXOAuth2, true},
		{[]string{"LOGIN"}, mechPlain, false},
		{[]string{"CRAM-MD5"}, mechPlain, false},
		{nil, mechPlain, false},
		{[]string{}, mechPlain, false},
		// Capability tokens are not mechanism names; mechanismsFromCaps exists to
		// turn one into the other, and this pins that the conversion is required
		// rather than silently double-handled here.
		{[]string{"AUTH=PLAIN"}, mechPlain, false},
		{[]string{"AUTH="}, mechPlain, false},
		// An empty name must not match everything.
		{[]string{"PLAIN"}, "", false},
	}
	for _, c := range cases {
		if got := mechanismOffered(c.mechs, c.want); got != c.offered {
			t.Errorf("mechanismOffered(%q, %q) = %v, want %v", c.mechs, c.want, got, c.offered)
		}
	}
}

func TestDedupeFold(t *testing.T) {
	got := dedupeFold([]string{"plain", "PLAIN", "login", "Plain"})
	if strings.Join(got, ",") != "plain,login" {
		t.Errorf("dedupeFold = %q, want the first spelling of each name in order", got)
	}
	if len(dedupeFold(nil)) != 0 {
		t.Error("dedupeFold(nil) must be empty")
	}
}

func TestAuthChoiceStringNeverContainsTheSecret(t *testing.T) {
	choice, err := imapAuth([]string{"PLAIN"}, "ops@example.test", passwordCreds())
	if err != nil {
		t.Fatal(err)
	}
	text := choice.String()
	if strings.Contains(text, testSecret) {
		t.Errorf("String() leaked the secret: %q", text)
	}
	if !strings.Contains(text, "PLAIN") || !strings.Contains(text, "ops@example.test") {
		t.Errorf("String() = %q, want mechanism and user", text)
	}
	if !strings.Contains(text, "set("+strconv.Itoa(len(testSecret))+" bytes)") {
		t.Errorf("String() = %q, want the secret described by length only", text)
	}
	empty := authChoice{Mechanism: mechPlain, User: "u"}
	if !strings.Contains(empty.String(), "absent") {
		t.Errorf("String() for an empty secret = %q, want absent", empty)
	}
}

func TestSecretPresence(t *testing.T) {
	if got := secretPresence(""); got != "absent" {
		t.Errorf("secretPresence(\"\") = %q", got)
	}
	if got := secretPresence("1234"); !strings.Contains(got, "4 bytes") || strings.Contains(got, "1234") {
		t.Errorf("secretPresence = %q, want a length and no content", got)
	}
}

func TestNewSASLClient(t *testing.T) {
	plain, ok := newSASLClient(authChoice{Mechanism: mechPlain, User: "u@example.test", Secret: testSecret})
	if !ok {
		t.Fatal("no client for PLAIN")
	}
	mech, resp, err := plain.Start()
	if err != nil {
		t.Fatalf("PLAIN Start: %v", err)
	}
	if mech != mechPlain {
		t.Errorf("PLAIN reports mechanism %q", mech)
	}
	// SASL PLAIN is authzid \0 authcid \0 password; an empty authzid is the
	// documented choice here, so the response must start with the separator.
	if !bytes.HasPrefix(resp, []byte("\x00u@example.test\x00")) {
		t.Errorf("PLAIN response = %q, want an empty authorization id then the user", resp)
	}
	if !bytes.Contains(resp, []byte(testSecret)) {
		t.Error("PLAIN response must carry the password it is authenticating with")
	}

	login, ok := newSASLClient(authChoice{Mechanism: mechLogin, User: "u", Secret: testSecret})
	if !ok {
		t.Fatal("no client for LOGIN")
	}
	if mech, _, err := login.Start(); err != nil || mech != mechLogin {
		t.Errorf("LOGIN Start = (%q, err %v), want LOGIN", mech, err)
	}

	oauth, ok := newSASLClient(authChoice{Mechanism: mechXOAuth2, User: "u", Secret: "tok"})
	if !ok {
		t.Fatal("no client for XOAUTH2")
	}
	if _, _, err := oauth.Start(); err != nil {
		t.Errorf("XOAUTH2 Start: %v", err)
	}

	// An unknown mechanism has no client: callers must not invent one.
	if _, ok := newSASLClient(authChoice{Mechanism: "CRAM-MD5", User: "u", Secret: "s"}); ok {
		t.Error("newSASLClient accepted a mechanism it does not implement")
	}
	if _, ok := newSASLClient(authChoice{}); ok {
		t.Error("newSASLClient accepted an empty choice")
	}
}

func TestXOAuth2ClientWireFormat(t *testing.T) {
	c := &xoauth2Client{user: "ops@example.test", accessToken: "ya29.token"}
	mech, resp, err := c.Start()
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	if mech != mechXOAuth2 {
		t.Errorf("mechanism = %q, want %q", mech, mechXOAuth2)
	}
	want := "user=ops@example.test\x01auth=Bearer ya29.token\x01\x01"
	if string(resp) != want {
		t.Errorf("initial response = %q, want %q", resp, want)
	}

	// A rejected token comes back as a challenge describing the error. Answering
	// it would keep authenticating with a credential the server refused, so the
	// only correct reply is empty, which aborts the exchange.
	answer, err := c.Next([]byte(`{"status":"401","schemes":["Bearer"]}`))
	if err != nil {
		t.Fatalf("Next: %v", err)
	}
	if len(answer) != 0 {
		t.Errorf("Next returned %q, want an empty response", answer)
	}
	if _, err := c.Next(nil); err == nil {
		t.Error("Next accepted an empty challenge")
	}

	if _, _, err := (&xoauth2Client{user: "u"}).Start(); err == nil {
		t.Error("Start accepted a missing access token")
	}
	if _, _, err := (&xoauth2Client{accessToken: "t"}).Start(); err == nil {
		t.Error("Start accepted a missing user name")
	}
}
