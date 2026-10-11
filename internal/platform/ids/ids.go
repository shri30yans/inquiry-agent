// Package ids generates and validates the identifiers used across the platform.
//
// Ownership: identifier format only. It does not own entity semantics.
//
// Database columns are PostgreSQL `uuid`; repositories pass these strings as
// parameters and read them back with an explicit `id::text` cast so no Go type
// depends on a pgx UUID codec (see docs/architecture/data-model.md).
package ids

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// New returns a time-ordered UUID v7 string. Time ordering keeps B-tree index
// locality for append-heavy tables such as audit_events and messages.
func New() string {
	u, err := uuid.NewV7()
	if err != nil {
		// uuid.NewV7 only fails if the system entropy source fails, which is
		// unrecoverable for a service that mints identifiers for every record.
		panic(fmt.Sprintf("ids: entropy source unavailable: %v", err))
	}
	return u.String()
}

// NewAt is a deterministic UUID v7 for tests: rand bytes come from a seeded
// stream so golden-file tests stay stable.
func NewAt(t time.Time, seq uint64) string {
	b := make([]byte, 16)
	ms := uint64(t.UnixMilli())
	b[0] = byte(ms >> 40)
	b[1] = byte(ms >> 32)
	b[2] = byte(ms >> 24)
	b[3] = byte(ms >> 16)
	b[4] = byte(ms >> 8)
	b[5] = byte(ms)
	b[6] = byte(0x70 | (seq>>8)&0x0f)
	b[7] = byte(seq)
	_, _ = rand.Read(b[8:])
	b[8] = (b[8] & 0x3f) | 0x80
	u, err := uuid.FromBytes(b)
	if err != nil {
		panic(fmt.Sprintf("ids: constructed 16 bytes were not a UUID: %v", err))
	}
	return u.String()
}

// RandomToken returns n bytes of URL-safe random data as hex, for API keys,
// approval nonces, lease owners and correlation identifiers.
func RandomToken(n int) (string, error) {
	if n < 8 || n > 128 {
		return "", fmt.Errorf("ids: token length %d out of range 8..128", n)
	}
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("ids: entropy source unavailable: %w", err)
	}
	return hex.EncodeToString(b), nil
}

// Validate reports whether s is a well-formed UUID.
func Validate(s string) error {
	if _, err := uuid.Parse(s); err != nil {
		return fmt.Errorf("ids: %q is not a valid identifier", s)
	}
	return nil
}
