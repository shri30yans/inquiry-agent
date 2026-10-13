// Package ids generates the identifiers and unguessable tokens the platform
// uses, and validates the identifier format.
//
// Ownership: identifier and token format only. It does not own entity
// semantics, and it knows nothing about sessions or leases.
//
// Database columns are PostgreSQL `uuid`; repositories pass these strings as
// parameters and read them back with an explicit `id::text` cast so no Go type
// depends on a pgx UUID codec (see docs/architecture/data-model.md).
package ids

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"

	"github.com/google/uuid"
)

// New returns a time-ordered UUID v7 string. Time ordering keeps B-tree index
// locality for append-heavy tables such as audit_events and messages.
func New() string {
	u, err := uuid.NewV7()
	if err != nil {
		// uuid.NewV7 fails only when the system entropy source fails. There is
		// no correct way to mint an identifier for a customer record at that
		// point, so the process stops rather than inventing one.
		panic(fmt.Sprintf("ids: entropy source unavailable: %v", err))
	}
	return u.String()
}

// RandomToken returns n bytes of cryptographically random data as hex, for
// things that must not be guessable and must not be UUID-shaped: session
// tokens, approval nonces, lease owners.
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
