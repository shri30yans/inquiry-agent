package ids

import (
	"encoding/hex"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// These are the three contracts every other package silently relies on: an
// identifier that is time-ordered (so B-tree writes stay append-only), a token
// that is unguessable, and a validator that rejects anything the database would
// refuse. A regression in any of them is invisible until rows are wrong.

func TestNewIsTimeOrderedUUIDv7(t *testing.T) {
	const n = 200
	seen := make(map[string]bool, n)
	prev := New()
	if err := Validate(prev); err != nil {
		t.Fatalf("New produced %q: %v", prev, err)
	}
	for i := 0; i < n; i++ {
		next := New()
		if err := Validate(next); err != nil {
			t.Fatalf("New produced %q: %v", next, err)
		}
		if seen[next] {
			t.Fatalf("New returned the same identifier twice: %q", next)
		}
		seen[next] = true
		// String order equals byte order for a UUID, and a v7 UUID is time
		// major, so identifiers minted later must sort later.
		if next <= prev {
			t.Fatalf("identifiers are not ordered: %q came after %q", next, prev)
		}
		prev = next
	}
}

func TestNewIsVersion7(t *testing.T) {
	raw, err := uuid.Parse(New())
	if err != nil {
		t.Fatalf("New is not a parseable UUID: %v", err)
	}
	if v := raw.Version(); v != 7 {
		t.Errorf("New returned UUID version %d, want 7", v)
	}
}

func TestRandomTokenLengths(t *testing.T) {
	for _, n := range []int{8, 32, 127, 128} {
		tok, err := RandomToken(n)
		if err != nil {
			t.Fatalf("RandomToken(%d): %v", n, err)
		}
		if len(tok) != 2*n {
			t.Errorf("RandomToken(%d) returned %d hex chars, want %d", n, len(tok), 2*n)
		}
		if _, err := hex.DecodeString(tok); err != nil {
			t.Errorf("RandomToken(%d) is not hex: %v", n, err)
		}
		if strings.ToLower(tok) != tok {
			t.Errorf("RandomToken(%d) = %q, want lowercase hex", n, tok)
		}
	}
}

func TestRandomTokenRejectsUnsafeLengths(t *testing.T) {
	// Shorter than 8 bytes is guessable; longer than 128 is a storage DoS vector
	// for whoever persists it. Both must be refused, not silently clamped.
	for _, n := range []int{0, 1, 7, 129, 1000, -1} {
		if tok, err := RandomToken(n); err == nil {
			t.Errorf("RandomToken(%d) = %q, want an error", n, tok)
		}
	}
}

func TestRandomTokensAreDistinct(t *testing.T) {
	a, err := RandomToken(32)
	if err != nil {
		t.Fatal(err)
	}
	b, err := RandomToken(32)
	if err != nil {
		t.Fatal(err)
	}
	if a == b {
		t.Fatalf("two tokens are identical: %q", a)
	}
}

func TestValidate(t *testing.T) {
	cases := []struct {
		name    string
		in      string
		wantErr bool
	}{
		{"uuidv7 from New", New(), false},
		{"uuidv4", "3f2504e0-4f89-11d3-9a0c-0305e82c3301", false},
		{"uppercase", strings.ToUpper("3f2504e0-4f89-11d3-9a0c-0305e82c3301"), false},
		{"empty", "", true},
		{"plain word", "not-an-id", true},
		{"sql injection attempt", "1'; DROP TABLE customers;--", true},
		{"too short", "3f2504e0-4f89-11d3-9a0c-0305e82c330", true},
	}
	for _, c := range cases {
		err := Validate(c.in)
		if c.wantErr && err == nil {
			t.Errorf("%s: Validate(%q) = nil, want an error", c.name, c.in)
		}
		if !c.wantErr && err != nil {
			t.Errorf("%s: Validate(%q) = %v, want nil", c.name, c.in, err)
		}
	}
}
