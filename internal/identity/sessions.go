package identity

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

// Session token construction.
//
// A session token is opaque and returned exactly once: the database stores only
// its SHA-256 digest, so a dump of auth_sessions cannot mint a live session and
// a stolen digest is not a stolen login. The token is 32 bytes of CSPRNG output
// rendered as hex, which is 64 characters of presentation for 256 bits of
// entropy.
const (
	// SessionTokenBytes is the entropy of one bearer token.
	SessionTokenBytes = 32
	// TokenHintLen is how much of the token is stored in the clear. Eight hex
	// characters is four nibbles of collision space per user: enough for an
	// operator to say "the session ending in 1a2b3c4d" in a support
	// conversation, far too little to reconstruct or guess a token.
	TokenHintLen = 8

	// DefaultSessionTTL matches SESSION_TTL_MINUTES=720 in configuration: a
	// working day plus commute, long enough that a human is not logged out
	// mid-task, short enough that an abandoned laptop does not stay live
	// indefinitely.
	DefaultSessionTTL = 12 * time.Hour
	// DefaultTouchInterval bounds how often a session write is allowed. Without
	// it, every authenticated request — including the polling an inbox UI does
	// — would UPDATE auth_sessions, turning read-heavy traffic into a write
	// convoy on one table for no security benefit.
	DefaultTouchInterval = time.Minute
	// DefaultAbsoluteSessionCap is the hard ceiling on a session's life even if
	// the client keeps touching it. A renewable session that never dies is a
	// stolen-token incident waiting to be discovered.
	DefaultAbsoluteSessionCap = 90 * 24 * time.Hour
)

// Session is one app-issued bearer session (AUTH_MODE=app).
//
// auth_sessions has no org_id, like users and organizations before it: a session
// belongs to a person, and which tenants that person may enter is resolved from
// their memberships on every authenticate.
type Session struct {
	ID         string
	UserID     string
	TokenHash  string
	TokenHint  string
	ExpiresAt  time.Time
	RevokedAt  *time.Time
	LastUsedAt *time.Time
	CreatedIP  string
	UserAgent  string
	CreatedAt  time.Time
}

// IssuedSession is a persisted session plus the one-time bearer token. The token
// field is the only place the secret exists in Go, and it is the caller's job to
// put it exactly one place: a response header.
type IssuedSession struct {
	Session Session
	Token   string
}

// SessionPolicy is the expiry and write-amplification policy for sessions.
type SessionPolicy struct {
	// TTL is how long a session lives from creation.
	TTL time.Duration
	// TouchInterval is the minimum gap between last_used_at writes.
	TouchInterval time.Duration
}

// DefaultSessionPolicy returns the policy the application ships with.
func DefaultSessionPolicy() SessionPolicy {
	return SessionPolicy{TTL: DefaultSessionTTL, TouchInterval: DefaultTouchInterval}
}

// Valid rejects a policy that would create sessions that never expire or that
// write on every request: both are configuration typos with security or capacity
// consequences, so they fail at construction.
func (p SessionPolicy) Valid() error {
	if p.TTL <= 0 || p.TTL > DefaultAbsoluteSessionCap {
		return fmt.Errorf("identity: session TTL %s outside 0..%s: %w", p.TTL, DefaultAbsoluteSessionCap, ErrInvalidInput)
	}
	if p.TouchInterval <= 0 {
		return fmt.Errorf("identity: session touch interval must be positive: %w", ErrInvalidInput)
	}
	return nil
}

// MintSession generates a token, its digest and hint, and returns the session
// row to insert alongside the bearer secret.
//
// created must come from the module's clock, never time.Now, so tests can pin
// expiry.
func MintSession(userID string, now time.Time, policy SessionPolicy, createdIP, userAgent string) (*IssuedSession, error) {
	if err := policy.Valid(); err != nil {
		return nil, err
	}
	if userID == "" {
		return nil, fmt.Errorf("identity: session needs a user id: %w", ErrInvalidInput)
	}
	token, err := ids.RandomToken(SessionTokenBytes)
	if err != nil {
		return nil, fmt.Errorf("identity: mint session token: %w", err)
	}
	hint, err := TokenHint(token)
	if err != nil {
		return nil, err
	}
	return &IssuedSession{
		Token: token,
		Session: Session{
			ID:        ids.New(),
			UserID:    userID,
			TokenHash: HashToken(token),
			TokenHint: hint,
			ExpiresAt: now.Add(policy.TTL),
			CreatedIP: createdIP,
			UserAgent: userAgent,
			CreatedAt: now,
		},
	}, nil
}

// HashToken is the value stored in token_hash. Lookup by digest is what makes a
// session table safe to read.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// TokenHint returns the display prefix the schema asks for.
func TokenHint(token string) (string, error) {
	if len(token) < TokenHintLen {
		return "", fmt.Errorf("identity: token shorter than %d characters: %w", TokenHintLen, ErrInvalidToken)
	}
	return token[:TokenHintLen], nil
}

// IsRevoked reports whether the session was explicitly revoked.
func (s Session) IsRevoked() bool { return s.RevokedAt != nil }

// IsExpired reports whether the session is past its deadline.
func (s Session) IsExpired(now time.Time) bool { return now.Sub(s.ExpiresAt) >= 0 }

// UsableAt reports whether a bearer of this session's token may still act.
func (s Session) UsableAt(now time.Time) bool { return !s.IsRevoked() && !s.IsExpired(now) }

// TouchDue reports whether presenting this token should rewrite last_used_at.
//
// The rule is "at most once per interval", evaluated from whichever is later:
// the last recorded use or the session's creation. Writing only on a change of
// >interval keeps a chatty client from turning every poll into an UPDATE, while
// still leaving an operator a real "last seen" timestamp.
func (s Session) TouchDue(now time.Time, interval time.Duration) bool {
	if interval <= 0 {
		return true
	}
	if s.IsRevoked() || s.IsExpired(now) {
		return false
	}
	reference := s.CreatedAt
	if s.LastUsedAt != nil && s.LastUsedAt.After(reference) {
		reference = *s.LastUsedAt
	}
	return now.Sub(reference) >= interval
}
