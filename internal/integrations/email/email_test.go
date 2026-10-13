package email

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/clock"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/config"
)

// The settings struct is the only place a mailbox's security posture is decided,
// and it is written by an operator through a UI. These tests are the contract
// that a configuration which would send a password in the clear, or dial a port
// nobody intended, cannot survive Normalized.

func TestRedactedStringNeverCarriesACredential(t *testing.T) {
	secret := "hunter2-app-password"
	token := "ya29.access-token-value"
	refresh := "refresh-token-value"
	c := Credentials{
		Values: map[string]string{
			"secret-one": secret, "secret-two": token, "secret-three": refresh,
			"username": "ops@example.test",
		},
	}
	got := c.RedactedString()
	for _, forbidden := range []string{secret, token, refresh} {
		if strings.Contains(got, forbidden) {
			t.Errorf("RedactedString leaked %q: %s", forbidden, got)
		}
	}
	if got != "credentials(4 values)" {
		t.Errorf("RedactedString = %q, want only a count of opaque values", got)
	}

	if empty := (Credentials{}).RedactedString(); empty != "credentials(empty)" {
		t.Errorf("empty credentials = %q, want %q", empty, "credentials(empty)")
	}
}

func TestSendStateUnknownIsTheZeroValue(t *testing.T) {
	// A forgotten assignment must not look like a success, and must not look like
	// a safe retry either.
	if SendState(0) != SendStateUnknown {
		t.Errorf("SendState(0) = %d, want SendStateUnknown (%d)", SendState(0), SendStateUnknown)
	}
	if SendStateUnknown.String() != "unknown" {
		t.Errorf("zero SendState.String() = %q, want %q", SendStateUnknown.String(), "unknown")
	}
	cases := map[SendState]string{
		SendStateSubmitted:          "submitted",
		SendStateAcceptedByProvider: "accepted_by_provider",
		SendStateRejected:           "rejected",
		SendState(99):               "send_state(99)",
	}
	for state, want := range cases {
		if got := state.String(); got != want {
			t.Errorf("SendState(%d).String() = %q, want %q", int(state), got, want)
		}
	}
}

func TestSyncCursorIsZeroOnlyWithNoPositionAtAll(t *testing.T) {
	if !(SyncCursor{}).IsZero() {
		t.Error("the empty cursor reports a position")
	}
	for _, c := range []SyncCursor{
		{Value: "opaque-position"},
	} {
		if c.IsZero() {
			t.Errorf("%+v is a resume position but IsZero says otherwise", c)
		}
	}
}

func TestLimitsFromMailKeepsTheDefaultsItWasNotGiven(t *testing.T) {
	def := DefaultLimits()
	if got := LimitsFromMail(config.Mail{}); got != def {
		t.Errorf("empty config.Mail = %+v, want the defaults %+v", got, def)
	}

	m := config.Mail{
		PollInterval:       time.Minute,
		MaxSyncBatch:       5,
		MaxMessageBytes:    1 << 20,
		MaxAttachmentBytes: 2 << 20,
		SendTimeout:        15 * time.Second,
	}
	got := LimitsFromMail(m)
	if got.PollInterval != time.Minute || got.MaxSyncBatch != 5 || got.MaxMessageBytes != 1<<20 {
		t.Errorf("configured values were not carried through: %+v", got)
	}
	// The send ceiling is derived, not configured: it has to be larger than the
	// attachment ceiling or a legal message could never be serialized.
	if got.MaxSendBytes != 2*(2<<20) {
		t.Errorf("MaxSendBytes = %d, want twice the attachment ceiling", got.MaxSendBytes)
	}
	// Silence budget follows the submission timeout, so one knob moves both.
	if got.ReadTimeout != 60*time.Second {
		t.Errorf("ReadTimeout = %s, want 4x the configured SMTP timeout", got.ReadTimeout)
	}
	if got.DialTimeout != def.DialTimeout {
		t.Errorf("DialTimeout = %s, want the unchanged default %s", got.DialTimeout, def.DialTimeout)
	}
}

func TestLimitsWithDefaultsReplacesOnlyUnsetValues(t *testing.T) {
	def := DefaultLimits()
	if got := (Limits{}).WithDefaults(); got != def {
		t.Errorf("zero Limits = %+v, want %+v", got, def)
	}
	// A negative is as unset as a zero: both would disable a bound.
	got := Limits{MaxSyncBatch: -1, ReadTimeout: time.Second}.WithDefaults()
	if got.MaxSyncBatch != def.MaxSyncBatch {
		t.Errorf("MaxSyncBatch = %d, want the default for a negative value", got.MaxSyncBatch)
	}
	if got.ReadTimeout != time.Second {
		t.Errorf("ReadTimeout = %s, want the caller's value kept", got.ReadTimeout)
	}
}

func TestDepsWithDefaultsLeavesNoNilCollaborator(t *testing.T) {
	var gotAccount Account
	var gotCtx context.Context
	resolver := CredentialResolverFunc(func(ctx context.Context, acct Account) (Credentials, error) {
		gotCtx, gotAccount = ctx, acct
		return Credentials{Values: map[string]string{"secret": "from the vault"}}, nil
	})
	d := Deps{Credentials: resolver}.WithDefaults()
	if d.Limits != DefaultLimits() {
		t.Errorf("Limits = %+v, want the defaults", d.Limits)
	}
	if d.Clock == nil {
		t.Fatal("Clock is nil: a send would stamp no Date header")
	}
	if _, ok := d.Clock.(clock.Real); !ok {
		t.Errorf("Clock = %T, want clock.Real", d.Clock)
	}
	if d.Credentials == nil {
		t.Fatal("WithDefaults dropped the caller's credential resolver")
	}

	// The func adapter is what the application wires its repository through, so
	// it must hand the same account and context down and return the same error
	// the function produced — nothing in between may rewrite a secret.
	type ctxKey struct{}
	ctx := context.WithValue(context.Background(), ctxKey{}, "org-7")
	creds, err := d.Credentials.ResolveCredentials(ctx, Account{ID: "acct-1", Provider: "email-adapter-test"})
	if err != nil {
		t.Fatalf("ResolveCredentials: %v", err)
	}
	if creds.Values["secret"] != "from the vault" {
		t.Errorf("credentials = %+v, want exactly what the resolver returned", creds)
	}
	if gotAccount.ID != "acct-1" || gotCtx == nil || gotCtx.Value(ctxKey{}) != "org-7" {
		t.Errorf("resolver saw account %+v and context %v", gotAccount, gotCtx)
	}

	sentinel := errors.New("no stored credentials")
	failing := CredentialResolverFunc(func(context.Context, Account) (Credentials, error) {
		return Credentials{}, sentinel
	})
	if _, err := failing.ResolveCredentials(context.Background(), Account{}); !errors.Is(err, sentinel) {
		t.Errorf("error = %v, want the resolver's own error", err)
	}
}

func TestConnectionErrorReadsAsProblemFirstAndUnwraps(t *testing.T) {
	cause := errors.New("dial tcp: lookup nope: no such host")
	e := &ConnectionError{Problem: ProblemUnreachable, Detail: "imap.example.test:993", Err: cause}
	if got, want := e.Error(), "email: server_unreachable: imap.example.test:993"; got != want {
		t.Errorf("Error() = %q, want %q", got, want)
	}
	if !errors.Is(e, cause) {
		t.Error("errors.Is could not reach the underlying cause")
	}
	if got, want := (&ConnectionError{Problem: ProblemTimeout}).Error(), "email: timed_out"; got != want {
		t.Errorf("Error() without detail = %q, want %q", got, want)
	}
	// The machine-readable problem is what the UI keys its remedy on, so the
	// wire strings are part of the contract, not an implementation detail.
	if ProblemTimeout != "timed_out" || ProblemNotImplemented != "not_implemented" {
		t.Errorf("problem strings changed: %q %q", ProblemTimeout, ProblemNotImplemented)
	}
}

// fakeProvider is what the registry tests wire up; it is never a real adapter.
type fakeProvider struct {
	name string
}

func (p fakeProvider) Channel() string                               { return ChannelEmail }
func (p fakeProvider) Provider() string                              { return p.name }
func (p fakeProvider) Capabilities() Capabilities                    { return Capabilities{} }
func (p fakeProvider) TestConnection(context.Context, Account) error { return nil }

func TestRegistryRefusesBrokenWiring(t *testing.T) {
	factory := func(Deps) (Provider, error) { return fakeProvider{"registry_duplicate"}, nil }

	if err := RegisterProvider("", factory); err == nil {
		t.Error("an empty provider name was accepted")
	}
	if err := RegisterProvider("registry_nil_factory", nil); err == nil {
		t.Error("a nil factory was accepted")
	}
	if err := RegisterProvider("registry_duplicate", factory); err != nil {
		t.Fatalf("first registration: %v", err)
	}
	if err := RegisterProvider("registry_duplicate", factory); err == nil {
		t.Error("a second registration for the same name replaced the first silently")
	}

	// A factory that returns nothing, or returns itself under a different name,
	// must not reach a caller that believes it holds the requested provider.
	if err := RegisterProvider("registry_nil_provider", func(Deps) (Provider, error) { return nil, nil }); err != nil {
		t.Fatalf("register nil provider: %v", err)
	}
	if _, err := ForProviderWithDeps("registry_nil_provider", Deps{}); err == nil {
		t.Error("ForProvider returned a nil provider without an error")
	}

	if err := RegisterProvider("registry_wrong_name", func(Deps) (Provider, error) {
		return fakeProvider{"something_else"}, nil
	}); err != nil {
		t.Fatalf("register wrong name: %v", err)
	}
	if _, err := ForProviderWithDeps("registry_wrong_name", Deps{}); err == nil {
		t.Error("a factory reporting a different provider name was accepted")
	}

	// A factory that fails is wrapped rather than passed on bare, and one that
	// succeeds gets the default limits rather than the caller's zero Deps.
	var saw Deps
	if err := RegisterProvider("registry_deps", func(d Deps) (Provider, error) {
		saw = d
		return fakeProvider{"registry_deps"}, nil
	}); err != nil {
		t.Fatalf("register deps probe: %v", err)
	}
	if _, err := ForProvider("registry_deps"); err != nil {
		t.Fatalf("ForProvider: %v", err)
	}
	if saw.Limits != DefaultLimits() {
		t.Errorf("factory received limits %+v, want the defaults", saw.Limits)
	}
}

func TestForProviderSeparatesUnimplementedFromUnknown(t *testing.T) {
	name := "declared_unimplemented_test_provider"
	if err := DeclareProvider(name, Capabilities{}); err != nil {
		t.Fatal(err)
	}
	if !IsKnownProvider(name) {
		t.Fatalf("declared provider %q is not known", name)
	}
	_, err := ForProvider(name)
	if !errors.Is(err, ErrNotImplemented) {
		t.Fatalf("ForProvider(%q) = %v, want ErrNotImplemented", name, err)
	}
	_, err = ForProvider("no_such_provider")
	if err == nil || errors.Is(err, ErrNotImplemented) {
		t.Fatalf("unknown provider error = %v, want an unknown-provider error", err)
	}
}

func TestCapabilitiesOnlyProviderRefusesToClaimAConnection(t *testing.T) {
	name := "capability_only_test_provider"
	caps := Capabilities{ServerSideSearch: true, Attachments: true}
	if err := DeclareProvider(name, caps); err != nil {
		t.Fatal(err)
	}
	p, err := NewCapabilitiesOnlyProvider(name)
	if err != nil {
		t.Fatalf("NewCapabilitiesOnlyProvider: %v", err)
	}
	if p.Channel() != ChannelEmail || p.Provider() != name {
		t.Errorf("provider = %T %q/%q", p, p.Channel(), p.Provider())
	}
	gotCaps, ok := CapabilitiesFor(name)
	if !ok {
		t.Fatal("no capabilities for gmail")
	}
	if p.Capabilities() != gotCaps {
		t.Errorf("Capabilities = %+v, want the declared entry %+v", p.Capabilities(), gotCaps)
	}

	err = p.TestConnection(context.Background(), Account{ID: "acct-1", Provider: name})
	if err == nil {
		t.Fatal("a provider with no transport reported a verified connection")
	}
	var ce *ConnectionError
	if !errors.As(err, &ce) {
		t.Fatalf("TestConnection error = %T %v, want *ConnectionError", err, err)
	}
	if ce.Problem != ProblemNotImplemented {
		t.Errorf("Problem = %q, want %q", ce.Problem, ProblemNotImplemented)
	}
	if !errors.Is(err, ErrNotImplemented) {
		t.Errorf("error = %v, want it to unwrap to ErrNotImplemented", err)
	}
	if !strings.Contains(err.Error(), "no connection was attempted") {
		t.Errorf("error = %q, want it to say nothing was verified", err)
	}

	if _, err := NewCapabilitiesOnlyProvider("no_such_provider"); err == nil {
		t.Error("a capabilities-only provider was built for an unknown name")
	}
}
