package secrets_test

import (
	"bytes"
	"encoding/base64"
	"strings"
	"testing"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/secrets"
)

func testKey(t *testing.T) []byte {
	t.Helper()
	k := make([]byte, 32)
	for i := range k {
		k[i] = byte(i + 1)
	}
	return k
}

func newRegistry(t *testing.T) *secrets.Registry {
	t.Helper()
	r, err := secrets.NewRegistry(testKey(t))
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	return r
}

func TestNewRegistryKeyLength(t *testing.T) {
	for _, n := range []int{0, 16, 31, 33} {
		if _, err := secrets.NewRegistry(make([]byte, n)); err == nil {
			t.Errorf("NewRegistry accepted a %d-byte key", n)
		}
	}
	if _, err := secrets.NewRegistry(make([]byte, 32)); err != nil {
		t.Errorf("NewRegistry rejected a 32-byte key: %v", err)
	}
}

func TestSealOpenRoundTrip(t *testing.T) {
	r := newRegistry(t)
	for _, in := range []string{"", "a", "hunter2", "pass phrase with spaces", "unicode ünïcødé ✓"} {
		sealed, err := r.Seal(in)
		if err != nil {
			t.Fatalf("Seal(%q): %v", in, err)
		}
		got, err := r.Open(sealed)
		if err != nil {
			t.Fatalf("Open(%q): %v", in, err)
		}
		if got != in {
			t.Errorf("round trip changed %q into %q", in, got)
		}
		if in != "" && !secrets.IsSealed(sealed) {
			t.Errorf("Seal(%q) produced unversioned output %q", in, sealed)
		}
	}
}

// An empty value must stay empty rather than becoming ciphertext, so "this
// account has no password" survives a database round trip.
func TestSealEmptyStaysEmpty(t *testing.T) {
	r := newRegistry(t)
	sealed, err := r.Seal("")
	if err != nil {
		t.Fatal(err)
	}
	if sealed != "" {
		t.Fatalf("Seal(\"\") = %q, want empty", sealed)
	}
	if secrets.IsSealed(sealed) {
		t.Fatal("empty value reported as sealed")
	}
}

// Two seals of the same plaintext must differ, proving a per-record nonce
// instead of a reused one.
func TestSealUsesFreshNonce(t *testing.T) {
	r := newRegistry(t)
	a, err := r.Seal("same-input")
	if err != nil {
		t.Fatal(err)
	}
	b, err := r.Seal("same-input")
	if err != nil {
		t.Fatal(err)
	}
	if a == b {
		t.Fatal("two seals of one plaintext produced identical ciphertext")
	}
	for _, s := range []string{a, b} {
		got, err := r.Open(s)
		if err != nil {
			t.Fatalf("Open: %v", err)
		}
		if got != "same-input" {
			t.Fatalf("Open returned %q", got)
		}
	}
}

// Open must refuse anything that is not versioned ciphertext. Treating a
// plaintext-shaped value as plaintext would silently hide a storage bug that
// writes raw passwords.
func TestOpenRefusesUnsealedValues(t *testing.T) {
	r := newRegistry(t)
	for _, in := range []string{"hunter2", "enc:v0:AAAA", "enc:v2:AAAA", base64.StdEncoding.EncodeToString([]byte("hunter2"))} {
		if _, err := r.Open(in); err == nil {
			t.Errorf("Open(%q) accepted a value that is not v1 ciphertext", in)
		} else if strings.Contains(err.Error(), in) {
			t.Errorf("Open error text echoes the value: %v", err)
		}
	}
}

func TestOpenDetectsTampering(t *testing.T) {
	r := newRegistry(t)
	sealed, err := r.Seal("account-password")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(sealed, secrets.Prefix))
	if err != nil {
		t.Fatal(err)
	}

	tampered := append([]byte(nil), raw...)
	tampered[len(tampered)-1] ^= 0x01
	if _, err := r.Open(secrets.Prefix + base64.StdEncoding.EncodeToString(tampered)); err == nil {
		t.Fatal("Open accepted a modified ciphertext")
	}

	// Truncation must fail closed too.
	if _, err := r.Open(secrets.Prefix + base64.StdEncoding.EncodeToString(raw[:8])); err == nil {
		t.Fatal("Open accepted a truncated ciphertext")
	}
	if _, err := r.Open(secrets.Prefix); err == nil {
		t.Fatal("Open accepted an empty payload")
	}
}

func TestOpenWithDifferentKeyFails(t *testing.T) {
	r1, err := secrets.NewRegistry(testKey(t))
	if err != nil {
		t.Fatal(err)
	}
	key2 := bytes.Repeat([]byte{0xaa}, 32)
	r2, err := secrets.NewRegistry(key2)
	if err != nil {
		t.Fatal(err)
	}
	sealed, err := r1.Seal("shared input")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r2.Open(sealed); err == nil {
		t.Fatal("a second key decrypted the first key's ciphertext")
	}
}

// The version prefix is authenticated data, so a v1 blob cannot be replayed
// under another version label.
func TestOpenRejectsRelabelledPrefix(t *testing.T) {
	r := newRegistry(t)
	sealed, err := r.Seal("value")
	if err != nil {
		t.Fatal(err)
	}
	relabelled := "enc:v2:" + strings.TrimPrefix(sealed, secrets.Prefix)
	if _, err := r.Open(relabelled); err == nil {
		t.Fatal("Open accepted ciphertext re-labelled to another version")
	}
}

func TestRedactRemovesSecretMaterial(t *testing.T) {
	cases := []struct {
		name string
		in   string
		leak string
		want string
	}{
		{"key equals value", "connecting with password=hunter2 now", "hunter2", "password="},
		{"key colon value", `config says secret: "abc12345"`, "abc12345", "secret:"},
		{"value containing colons", "secret=abc:def:ghi", "def", "secret="},
		{"value containing base64 padding", "access_token=QVNJQUlPSUQ=", "QVNJQUlPSUQ=", "access_token="},
		{"api key header", "x-api-key:ABCDEFGH12345678", "ABCDEFGH12345678", "x-api-key:"},
		{"connection string", "postgres://alice:s3cret@localhost:5432/app", "s3cret", "://alice:"},
		{"bearer token", "Authorization: Bearer eyJhbGciOiJIUzI1NiIsInR5cCI6", "eyJhbGciOiJIUzI1NiIsInR5cCI6", "Bearer"},
		{"openai style key", "using sk-proj-AbCdEfGhIjKlMnOp for models", "sk-proj-AbCdEfGhIjKlMnOp", ""},
		{"app password", "imap login abcd efgh ijkl mnop failed", "mnop", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := secrets.Redact(c.in)
			if strings.Contains(got, c.leak) {
				t.Errorf("Redact leaked %q\n in:  %s\n out: %s", c.leak, c.in, got)
			}
			if !strings.Contains(got, "[redacted]") {
				t.Errorf("Redact left %q untouched", c.in)
			}
			if c.want != "" && !strings.Contains(got, c.want) {
				t.Errorf("Redact dropped the context %q from %q", c.want, got)
			}
		})
	}
}

func TestRedactLeavesOrdinaryTextAlone(t *testing.T) {
	for _, in := range []string{
		"job claimed by worker-1",
		"workflow run finished in 1200ms",
		"conversation 018f2b6e-0000-7000-8000-000000000000 synced",
	} {
		if got := secrets.Redact(in); got != in {
			t.Errorf("Redact changed ordinary text\n in:  %s\n out: %s", in, got)
		}
	}
}
