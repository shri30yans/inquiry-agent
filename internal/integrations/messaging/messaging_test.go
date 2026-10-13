package messaging

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/clock"
)

func TestNormalizeNumberIdentity(t *testing.T) {
	cases := []struct {
		raw  string
		want string
	}{
		// The two forms of the same number the function exists to reconcile: the
		// wa_id a webhook carries and the string a human types into a form.
		{"19876543210", "+19876543210"},
		{"+1 (987) 654-3210", "+19876543210"},
		{"  +91 98765 43210 ", "+919876543210"},
		{"+44.20.7946.0958", "+442079460958"},
		// Rejected: not a phone number, so the caller surfaces it instead of
		// storing an identity that matches nobody.
		{"", ""},
		{"   ", ""},
		{"abc", ""},
		{"+1 987 654 32 10 ext 5", ""},
		{"12345", ""},
		{"1234567890123456", ""},
		{"+1-987-654-3210!", ""},
	}
	for _, c := range cases {
		if got := NormalizeNumberIdentity(c.raw); got != c.want {
			t.Errorf("NormalizeNumberIdentity(%q) = %q, want %q", c.raw, got, c.want)
		}
	}
}

func TestDeliveryStatusColumnOnlyNamesRealStates(t *testing.T) {
	// Each mapping is the exact string the messages.delivery_status CHECK in
	// migrations/0005_inbox.sql accepts. StatusOther deliberately has none: an
	// unmodelled provider answer must not be forced onto a column value.
	cases := map[DeliveryStatus]string{
		StatusSent:      "accepted_by_provider",
		StatusDelivered: "delivered",
		StatusRead:      "read",
		StatusFailed:    "failed",
		StatusOther:     "",
	}
	for status, want := range cases {
		if got := status.DeliveryStatusColumn(); got != want {
			t.Errorf("%q.DeliveryStatusColumn() = %q, want %q", status, got, want)
		}
	}
}

func TestUnknownDeliveryStatusHasNoColumn(t *testing.T) {
	if got := DeliveryStatus("played").DeliveryStatusColumn(); got != "" {
		t.Fatalf("an unmodelled status mapped to column %q", got)
	}
}

func TestSendStateZeroIsUnknown(t *testing.T) {
	// The zero value must be the honest answer: an adapter that forgets to assign
	// a state cannot look like a successful send.
	var s SendState
	if s != SendStateUnknown {
		t.Fatalf("zero SendState = %q, want unknown", s)
	}
	if SendStateUnknown.String() != "unknown" {
		t.Errorf("String() = %q", SendStateUnknown.String())
	}
	if SendStateAcceptedByProvider.String() != "accepted_by_provider" {
		t.Errorf("String() = %q", SendStateAcceptedByProvider.String())
	}
	if SendStateRejected.String() != "rejected" {
		t.Errorf("String() = %q", SendStateRejected.String())
	}
}

func TestCredentialsRedactedStringNamesNoValues(t *testing.T) {
	c := Credentials{AccessToken: "EAAB-sensitive-token", WebhookVerifyToken: "verify-secret"}
	got := c.RedactedString()
	if got != "credentials(access_token=set webhook_verify_token=set)" {
		t.Errorf("RedactedString() = %q", got)
	}
	empty := Credentials{}
	if empty.RedactedString() != "credentials(empty)" {
		t.Errorf("empty credentials = %q", empty.RedactedString())
	}
}

func TestContactIdentityPrefersAddress(t *testing.T) {
	if got := (Contact{Address: "+919876543210", ProviderID: "919876543210"}).Identity(); got != "+919876543210" {
		t.Errorf("Identity() = %q", got)
	}
	if got := (Contact{ProviderID: "919876543210"}).Identity(); got != "919876543210" {
		t.Errorf("Identity() = %q", got)
	}
	if got := (Contact{}).Identity(); got != "" {
		t.Errorf("empty contact identity = %q", got)
	}
}

func TestLimitsWithDefaultsFillsEveryCeiling(t *testing.T) {
	got := Limits{}.WithDefaults()
	d := DefaultLimits()
	if got != d {
		t.Fatalf("zero Limits = %+v, want defaults %+v", got, d)
	}
	// A partial struct keeps what the caller set and borrows the rest, so a
	// deployment that raises one ceiling does not silently drop the others.
	partial := Limits{MaxTextBytes: 100}.WithDefaults()
	if partial.MaxTextBytes != 100 || partial.MaxMediaBytes != d.MaxMediaBytes {
		t.Fatalf("partial limits = %+v", partial)
	}
	if partial.RequestTimeout <= 0 || partial.DialTimeout <= 0 {
		t.Fatalf("a zero timeout survived WithDefaults: %+v", partial)
	}
}

func TestMediaKindValid(t *testing.T) {
	for _, k := range []MediaKind{MediaImage, MediaVideo, MediaAudio, MediaDocument, MediaSticker} {
		if !k.Valid() {
			t.Errorf("%q should be valid", k)
		}
	}
	for _, k := range []MediaKind{"", "text", "template", "reaction"} {
		if k.Valid() {
			t.Errorf("%q should not be valid", k)
		}
	}
}

func TestDepsWithDefaultsWiresAClock(t *testing.T) {
	deps := Deps{}.WithDefaults()
	if deps.Clock == nil {
		t.Fatal("Deps.WithDefaults left Clock nil, so a parsed timestamp fallback would panic")
	}
	if _, ok := deps.Clock.(clock.Real); !ok {
		t.Errorf("default clock = %T, want clock.Real", deps.Clock)
	}
	fake := clock.NewFake(time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC))
	withFake := Deps{Clock: fake}.WithDefaults()
	if withFake.Clock != fake {
		t.Error("Deps.WithDefaults replaced a caller-supplied clock")
	}
}

func TestCredentialResolverFuncAdapts(t *testing.T) {
	want := errors.New("no credentials stored")
	r := CredentialResolverFunc(func(_ context.Context, acct Account) (Credentials, error) {
		if acct.ID != "acct-1" {
			t.Errorf("resolver saw account %q", acct.ID)
		}
		return Credentials{}, want
	})
	_, err := r.ResolveCredentials(context.Background(), Account{ID: "acct-1"})
	if !errors.Is(err, want) {
		t.Fatalf("ResolveCredentials error = %v", err)
	}
}
