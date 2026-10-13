package identity

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/clock"
)

func TestMintSessionShape(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	issued, err := MintSession("user-1", now, DefaultSessionPolicy(), "203.0.113.7", "Mozilla/5.0")
	if err != nil {
		t.Fatalf("MintSession: %v", err)
	}
	if len(issued.Token) != SessionTokenBytes*2 {
		t.Errorf("token length %d, want %d hex characters (%d bytes of entropy)",
			len(issued.Token), SessionTokenBytes*2, SessionTokenBytes)
	}
	if _, err := hex.DecodeString(issued.Token); err != nil {
		t.Errorf("token is not hex: %v", err)
	}
	if issued.Session.TokenHash == issued.Token {
		t.Error("the session stores the token instead of its digest")
	}
	if issued.Session.TokenHash == "" || len(issued.Session.TokenHash) != 64 {
		t.Errorf("token hash = %q, want a 64 character sha256 digest", issued.Session.TokenHash)
	}
	if issued.Session.TokenHint != issued.Token[:TokenHintLen] {
		t.Errorf("hint %q is not the first %d characters of the token", issued.Session.TokenHint, TokenHintLen)
	}
	if !issued.Session.ExpiresAt.Equal(now.Add(DefaultSessionTTL)) {
		t.Errorf("expiry %v, want %v", issued.Session.ExpiresAt, now.Add(DefaultSessionTTL))
	}
	if issued.Session.CreatedAt.IsZero() || issued.Session.ID == "" {
		t.Error("session must carry a minted id and a clock-supplied creation time")
	}
	if issued.Session.UserID != "user-1" || issued.Session.CreatedIP != "203.0.113.7" {
		t.Errorf("session identity fields not carried through: %+v", issued.Session)
	}
	// The database must not be able to reproduce a live token from what it holds.
	if strings.Contains(issued.Session.TokenHash, issued.Token) {
		t.Error("digest contains the token")
	}
}

func TestMintSessionRejectsUnusablePolicy(t *testing.T) {
	now := time.Now().UTC()
	for name, policy := range map[string]SessionPolicy{
		"zero ttl":       {},
		"negative ttl":   {TTL: -time.Minute, TouchInterval: time.Minute},
		"ttl beyond cap": {TTL: 200 * 24 * time.Hour, TouchInterval: time.Minute},
		"no touch floor": {TTL: time.Hour, TouchInterval: 0},
		"negative touch": {TTL: time.Hour, TouchInterval: -time.Second},
	} {
		if _, err := MintSession("user-1", now, policy, "", ""); err == nil {
			t.Errorf("%s: MintSession accepted an unusable policy", name)
		}
	}
	if _, err := MintSession("", now, DefaultSessionPolicy(), "", ""); err == nil {
		t.Error("MintSession accepted an empty user id")
	}
	// The default policy is what the rest of the suite assumes, so it must be
	// accepted by the same validation that rejects the unusable ones above.
	if _, err := MintSession("user-1", now, DefaultSessionPolicy(), "", ""); err != nil {
		t.Fatalf("DefaultSessionPolicy rejected: %v", err)
	}
}

func TestHashTokenIsSha256Hex(t *testing.T) {
	// A published vector, so a future refactor cannot quietly change the digest
	// construction and invalidate every stored session.
	sum := sha256.Sum256([]byte("abc"))
	if got := HashToken("abc"); got != hex.EncodeToString(sum[:]) {
		t.Fatalf("HashToken = %q, want %q", got, hex.EncodeToString(sum[:]))
	}
	if HashToken("abc") == HashToken("abd") {
		t.Fatal("different tokens hashed identically")
	}
	if _, err := TokenHint("short"); !errors.Is(err, ErrInvalidToken) {
		t.Errorf("TokenHint(short) err = %v, want ErrInvalidToken", err)
	}
}

func TestSessionTouchDue(t *testing.T) {
	created := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	minute := DefaultTouchInterval
	revoked := created

	// live returns a session inside its window. A zero ExpiresAt reads as expired,
	// which is the fail-closed behaviour of a partially built value; every case
	// here is about the touch policy, so each starts from a usable session.
	live := func() Session {
		return Session{CreatedAt: created, ExpiresAt: created.Add(24 * time.Hour)}
	}
	use := func(d time.Duration) *time.Time {
		v := created.Add(d)
		return &v
	}

	touchedRecently := live()
	touchedRecently.LastUsedAt = use(minute)
	staleLastUse := live()
	staleLastUse.CreatedAt = created.Add(-2 * minute)
	staleLastUse.LastUsedAt = use(-3 * minute)
	isRevoked := live()
	isRevoked.RevokedAt = &revoked
	isExpired := live()
	isExpired.ExpiresAt = created.Add(minute)
	fresh := live()

	cases := []struct {
		name    string
		session Session
		now     time.Time
		// interval is unset for the default one minute.
		interval time.Duration
		want     bool
		why      string
	}{
		{name: "first use after a minute", session: fresh, now: created.Add(minute), want: true,
			why: "a session never touched becomes due once the interval passes"},
		{name: "first use before a minute", session: fresh, now: created.Add(minute - time.Second), want: false,
			why: "a chatty client must not write twice in one minute"},
		{name: "touched recently", session: touchedRecently, now: created.Add(2*minute - time.Second), want: false,
			why: "the last write, not creation, sets the next deadline"},
		{name: "touched a minute ago", session: touchedRecently, now: created.Add(2 * minute), want: true,
			why: "the interval is measured from the last write"},
		{name: "creation is the later reference", session: staleLastUse, now: created, want: true,
			why: "a last_used_at older than creation must not suppress the write forever"},
		{name: "revoked", session: isRevoked, now: created.Add(10 * minute), want: false,
			why: "a revoked session is never written"},
		{name: "expired", session: isExpired, now: created.Add(10 * minute), want: false,
			why: "an expired session is never written"},
		{name: "unbounded interval", session: fresh, now: created, interval: 0, want: true,
			why: "an interval of zero means write on every request"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			interval := tc.interval
			if tc.name != "unbounded interval" {
				interval = minute
			}
			if got := tc.session.TouchDue(tc.now, interval); got != tc.want {
				t.Fatalf("TouchDue = %v, want %v: %s", got, tc.want, tc.why)
			}
		})
	}
}

func TestSessionUsability(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	session := Session{CreatedAt: now, ExpiresAt: now.Add(time.Hour)}
	if !session.UsableAt(now) {
		t.Fatal("a fresh session is not usable")
	}
	if !session.UsableAt(now.Add(time.Hour - time.Second)) {
		t.Fatal("a session still inside its window is not usable")
	}
	// Expiry is inclusive at the deadline: a caller checking at exactly
	// expires_at must be refused, or the window is a second wider than advertised.
	if session.UsableAt(now.Add(time.Hour)) {
		t.Fatal("a session usable at its deadline")
	}
	if session.UsableAt(now.Add(time.Hour + time.Second)) {
		t.Fatal("an expired session is usable")
	}
	revoked := now.Add(time.Minute)
	session.RevokedAt = &revoked
	if session.UsableAt(now.Add(2 * time.Minute)) {
		t.Fatal("a revoked session is usable")
	}
	if !session.IsRevoked() {
		t.Fatal("IsRevoked false with a revoked_at set")
	}
}

func TestSessionPolicyDefaultsComeFromClock(t *testing.T) {
	// The fake clock is the module's only time source, so a session's expiry must
	// track it rather than the wall clock.
	clk := clock.NewFake(time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC))
	issued, err := MintSession("user-1", clk.Now(), DefaultSessionPolicy(), "", "")
	if err != nil {
		t.Fatalf("MintSession: %v", err)
	}
	if !issued.Session.UsableAt(clk.Now().Add(DefaultSessionTTL - time.Minute)) {
		t.Fatal("session unusable inside its window")
	}
	clk.Advance(DefaultSessionTTL)
	if issued.Session.UsableAt(clk.Now()) {
		t.Fatal("session usable at expiry")
	}
}
