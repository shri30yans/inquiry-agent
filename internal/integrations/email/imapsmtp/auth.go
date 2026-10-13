package imapsmtp

import (
	"errors"
	"fmt"
	"strings"

	"github.com/emersion/go-sasl"

	"github.com/zyphrlabs/inquiry-agent/internal/integrations/email"
)

// SASL mechanism names this adapter can negotiate.
const (
	mechPlain   = "PLAIN"
	mechLogin   = "LOGIN"
	mechXOAuth2 = "XOAUTH2"
)

// authChoice is the negotiation result: which mechanism to use and what to send
// through it. Secret material lives in this value only for the duration of the
// exchange and is never formatted into an error.
type authChoice struct {
	// Mechanism is PLAIN, LOGIN or XOAUTH2.
	Mechanism string
	// LoginCommand is true for the IMAP LOGIN command, which is not SASL and
	// therefore negotiates nothing.
	LoginCommand bool
	User         string
	// Secret is the password for PLAIN/LOGIN, or the OAuth access token for
	// XOAUTH2.
	Secret string
}

// String makes an authChoice loggable without leaking the secret.
func (a authChoice) String() string {
	return fmt.Sprintf("auth{mechanism=%s user=%s secret=%s}", a.Mechanism, a.User, secretPresence(a.Secret))
}

// secretPresence reports whether a secret is set without reproducing it.
func secretPresence(s string) string {
	if s == "" {
		return "absent"
	}
	return fmt.Sprintf("set(%d bytes)", len(s))
}

// authProfile is the per-protocol half of the decision: which credential fields
// hold the secret, which stored credential an operator must set when they do not,
// and whether a server that advertises nothing may still be asked to log in.
//
// It exists so pickAuth holds one rule table for both protocols instead of two
// parallel copies that can drift apart.
//
// The profiles are immutable values passed by argument, not a registry, so
// pickAuth stays a pure function and nothing here is shared mutable state.
type authProfile struct {
	// loginCredentialType and oauthCredentialType are channel_accounts
	// credential_type values, so the "no credential" error names the field that
	// actually fixes it.
	loginCredentialType string
	oauthCredentialType string
	password            func(email.Credentials) string
	token               func(email.Credentials) string
	// unadvertisedLoginCommand is IMAP-only. RFC 3501 requires the LOGIN command
	// even on a server that advertises no SASL mechanism, so an empty advertisement
	// list still leaves a way in. SMTP has no equivalent: AUTH to a server that
	// never offered it fails with a message that blames the password.
	unadvertisedLoginCommand bool
}

var (
	imapProfile = authProfile{
		loginCredentialType:      "imap_login",
		oauthCredentialType:      "imap_oauth",
		password:                 func(c email.Credentials) string { return c.Values["imap_login"] },
		token:                    func(c email.Credentials) string { return c.Values["imap_oauth"] },
		unadvertisedLoginCommand: true,
	}
	smtpProfile = authProfile{
		loginCredentialType: "smtp_login",
		oauthCredentialType: "smtp_oauth",
		password:            func(c email.Credentials) string { return c.Values["smtp_login"] },
		token:               func(c email.Credentials) string { return c.Values["smtp_oauth"] },
	}
)

// requireCredential reports whether the account carries any usable secret for
// this protocol, without naming or echoing it. The pre-dial checks in
// TestConnection and Send and the negotiation in pickAuth all go through here, so
// "an account needs a password or a token" is stated once.
func (p authProfile) requireCredential(creds email.Credentials) error {
	if p.password(creds) == "" && p.token(creds) == "" {
		return fmt.Errorf("imapsmtp: no credential material: the account must carry %s or %s",
			p.loginCredentialType, p.oauthCredentialType)
	}
	return nil
}

// errNoAuthMechanism means the server offered nothing usable for the
// credentials on hand.
var errNoAuthMechanism = errors.New("imapsmtp: server offers no usable authentication mechanism for these credentials")

// pickAuth decides how to authenticate one protocol of one account. It is a
// pure function because this is exactly where account setups go wrong, and the
// decision must be testable without a server.
//
// Rules, in order:
//
//  1. An OAuth access token plus a server offering XOAUTH2 means XOAUTH2.
//  2. A password prefers SASL PLAIN, then SASL LOGIN, then the IMAP LOGIN
//     command. Gmail app passwords are this case: a 16-character generated
//     secret authenticates as an ordinary PLAIN password, and nothing about
//     XOAUTH2 applies to them. That is why an app-password Gmail account needs
//     no OAuth client, and why a rejected password should prompt for an app
//     password rather than a re-authorization.
//  3. A token and a password with no XOAUTH2 support means the password is used;
//     the token is never sent as a password.
//  4. A token with no password and no XOAUTH2 support is a configuration error.
//     Falling back to sending the token as a password would put a bearer
//     credential into a channel the server treats as a password, so this adapter
//     refuses instead.
//
// serverMechs must be mechanism names, not capability tokens: a caller holding an
// IMAP capability set runs it through mechanismsFromCaps first, because "AUTH=PLAIN"
// is not the name of a mechanism.
func pickAuth(serverMechs []string, user string, creds email.Credentials, p authProfile) (authChoice, error) {
	if user == "" {
		return authChoice{}, errors.New("imapsmtp: authentication requires a user name")
	}
	if err := p.requireCredential(creds); err != nil {
		return authChoice{}, err
	}
	password, token := p.password(creds), p.token(creds)
	offered := func(m string) bool { return mechanismOffered(serverMechs, m) }

	if token != "" && offered(mechXOAuth2) {
		return authChoice{Mechanism: mechXOAuth2, User: user, Secret: token}, nil
	}
	if token != "" && password == "" {
		if len(serverMechs) == 0 {
			return authChoice{}, fmt.Errorf("%w: an OAuth token needs %s and this server advertises no mechanism at all",
				errNoAuthMechanism, mechXOAuth2)
		}
		return authChoice{}, fmt.Errorf("%w: this account stores an OAuth token but the server only offers %s",
			errNoAuthMechanism, strings.Join(serverMechs, ", "))
	}

	switch {
	case offered(mechPlain):
		return authChoice{Mechanism: mechPlain, User: user, Secret: password}, nil
	case offered(mechLogin):
		return authChoice{Mechanism: mechLogin, User: user, Secret: password}, nil
	case len(serverMechs) == 0 && p.unadvertisedLoginCommand:
		return authChoice{Mechanism: mechLogin, LoginCommand: true, User: user, Secret: password}, nil
	case len(serverMechs) == 0:
		return authChoice{}, fmt.Errorf("%w: this endpoint advertises no AUTH mechanisms at all, which usually means "+
			"a relay port rather than a submission endpoint", errNoAuthMechanism)
	default:
		return authChoice{}, fmt.Errorf("%w: server offers %s", errNoAuthMechanism, strings.Join(serverMechs, ", "))
	}
}

// imapAuth picks IMAP credentials: the login secret is the app password for the
// password path and the access token for the OAuth path.
func imapAuth(serverMechs []string, user string, creds email.Credentials) (authChoice, error) {
	return pickAuth(serverMechs, user, creds, imapProfile)
}

// smtpAuth does the same for the submission endpoint, which is a separate
// credential row on accounts where SMTP uses a different password.
func smtpAuth(serverMechs []string, user string, creds email.Credentials) (authChoice, error) {
	return pickAuth(serverMechs, user, creds, smtpProfile)
}

// mechanismOffered reports whether a mechanism appears in a server's list,
// case-insensitively: IMAP capability tokens and SMTP EHLO parameters disagree
// about case and both are legal.
func mechanismOffered(mechs []string, want string) bool {
	want = strings.ToUpper(strings.TrimSpace(want))
	for _, m := range mechs {
		for _, part := range strings.Fields(m) {
			if strings.ToUpper(part) == want {
				return true
			}
		}
	}
	return false
}

// mechanismsFromCapabilities flattens a capability list into mechanism names.
//
// IMAP advertises "AUTH=PLAIN" and "AUTH=XOAUTH2" as separate capability tokens,
// and a caller that has the whole capability line as one string is handled too.
// Anything in the list that is not an AUTH advertisement (IDLE, LOGINDISABLED,
// LIST-EXTENDED) is ignored: treating every capability as a mechanism would make
// a server that advertises IDLE but no AUTH look like one that advertised
// something unusable, and the LOGIN fallback would never fire.
//
// SMTP needs nothing here — its EHLO AUTH parameter is already a list of
// mechanism names, and smtpAuthMechs hands those to pickAuth directly.
func mechanismsFromCapabilities(caps []string) []string {
	var out []string
	for _, c := range caps {
		upper := strings.ToUpper(strings.TrimSpace(c))
		switch {
		case strings.HasPrefix(upper, "AUTH="):
			// One mechanism per token, and a whole line splits token by token.
			for _, tok := range strings.Fields(upper) {
				if name, ok := strings.CutPrefix(tok, "AUTH="); ok && name != "" {
					out = append(out, name)
				}
			}
		case upper == "AUTH" || strings.HasPrefix(upper, "AUTH "):
			// A keyword line: the names follow the keyword.
			out = append(out, strings.Fields(upper)[1:]...)
		}
	}
	return dedupeFold(out)
}

// dedupeFold removes case-insensitive duplicates while preserving order.
func dedupeFold(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		key := strings.ToUpper(s)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, s)
	}
	return out
}

// newSASLClient builds the go-sasl client for an authChoice, or returns
// ok=false when the choice is the plain IMAP LOGIN command.
func newSASLClient(a authChoice) (sasl.Client, bool) {
	switch a.Mechanism {
	case mechPlain:
		// identity is empty: it means "authorize as the authentication user",
		// which is what every mailbox here wants. An identity different from the
		// user name is a proxy-auth feature no supported provider enables.
		return sasl.NewPlainClient("", a.User, a.Secret), true
	case mechLogin:
		return sasl.NewLoginClient(a.User, a.Secret), true
	case mechXOAuth2:
		return &xoauth2Client{user: a.User, accessToken: a.Secret}, true
	default:
		return nil, false
	}
}

// xoauth2Client implements SASL XOAUTH2, the OAuth 2.0 mechanism Gmail and
// Microsoft document for their IMAP and SMTP endpoints.
//
// go-sasl has OAUTHBEARER (RFC 7625) but not XOAUTH2. The two differ in the
// first response's field layout and in the failure challenge, so this is a
// deliberately small implementation rather than a new dependency.
type xoauth2Client struct {
	user        string
	accessToken string
}

// Start implements sasl.Client. XOAUTH2 supports an initial response, so the
// whole exchange is one round trip when the server accepts the token.
func (c *xoauth2Client) Start() (mechanism string, initialResponse []byte, err error) {
	if c.user == "" || c.accessToken == "" {
		return "", nil, errors.New("imapsmtp: XOAUTH2 requires both a user name and an access token")
	}
	// user=<email>\1auth=Bearer <token>\1\1
	resp := "user=" + c.user + "\x01" + "auth=Bearer " + c.accessToken + "\x01" + "\x01"
	return mechXOAuth2, []byte(resp), nil
}

// Next implements sasl.Client. On failure the server sends a base64 JSON
// challenge describing the error; the client's only sane answer is an empty
// response, which aborts the exchange and lets the tagged NO carry the reason.
// Answering with anything else would keep authenticating against a token the
// server has already rejected.
func (c *xoauth2Client) Next(challenge []byte) ([]byte, error) {
	if len(challenge) == 0 {
		return nil, errors.New("imapsmtp: unexpected empty XOAUTH2 challenge")
	}
	return []byte{}, nil
}

var _ sasl.Client = (*xoauth2Client)(nil)
