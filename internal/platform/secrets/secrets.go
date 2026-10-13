// Package secrets protects provider credentials at rest and keeps them out of
// logs.
//
// Ownership: encryption, decryption and redaction of secret material. It does
// not know what a credential means to a mailbox — that is integrations' job.
//
// Design notes:
//   - AES-256-GCM with a per-record random nonce. Authentication is what makes
//     a tampered ciphertext fail loudly instead of returning garbage to a
//     provider.
//   - Output is versioned ("enc:v1:...") so a future key rotation can decrypt
//     old records while writing new ones under v2.
//   - The KEK comes from configuration. Envelope encryption against KMS is the
//     documented production upgrade path (docs/security/threat-model.md).
package secrets

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// Prefix marks encrypted material so a value can be identified as ciphertext
// without decrypting it.
const Prefix = "enc:v1:"

type Registry struct {
	gcm cipher.AEAD
}

// NewRegistry builds a registry from a 32-byte key.
func NewRegistry(key []byte) (*Registry, error) {
	if len(key) != 32 {
		return nil, fmt.Errorf("secrets: key must be 32 bytes, got %d", len(key))
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("secrets: cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("secrets: gcm: %w", err)
	}
	return &Registry{gcm: gcm}, nil
}

// Seal encrypts plaintext and returns a prefixed, base64-encoded string.
// An empty value seals to empty so "no password for this account" round-trips
// without special cases in every repository.
func (r *Registry) Seal(plaintext string) (string, error) {
	if plaintext == "" {
		return "", nil
	}
	nonce := make([]byte, r.gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", fmt.Errorf("secrets: nonce: %w", err)
	}
	// additionalData binds the ciphertext to the version prefix, so a v1 blob
	// cannot be replayed under another version label.
	ct := r.gcm.Seal(nonce, nonce, []byte(plaintext), []byte(Prefix))
	return Prefix + base64.StdEncoding.EncodeToString(ct), nil
}

// Open decrypts a value produced by Seal. It rejects anything that is not
// versioned ciphertext rather than treating it as plaintext, so a storage bug
// that writes raw passwords is detected instead of silently read back.
func (r *Registry) Open(sealed string) (string, error) {
	if sealed == "" {
		return "", nil
	}
	if !strings.HasPrefix(sealed, Prefix) {
		return "", errors.New("secrets: value is not versioned ciphertext; refusing to treat it as plaintext")
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(sealed, Prefix))
	if err != nil {
		return "", fmt.Errorf("secrets: decode: %w", err)
	}
	ns := r.gcm.NonceSize()
	if len(raw) < ns {
		return "", errors.New("secrets: ciphertext truncated")
	}
	nonce, ct := raw[:ns], raw[ns:]
	plaintext, err := r.gcm.Open(nil, nonce, ct, []byte(Prefix))
	if err != nil {
		return "", fmt.Errorf("secrets: open (key rotated or record tampered): %w", err)
	}
	return string(plaintext), nil
}

// IsSealed reports whether v looks like ciphertext from this package.
func IsSealed(v string) bool { return strings.HasPrefix(v, Prefix) }

// redactRules each capture the prefix worth keeping (the key name, the scheme,
// the word "bearer") in a named group and replace only the secret itself.
// Group-based templates matter: a value can contain ':' or '=' (base64, URLs),
// so trimming at the last delimiter instead of the matched key would leave part
// of the secret in the log.
var redactRules = []struct {
	re          *regexp.Regexp
	replacement string
}{
	{
		// Key=value / key: value pairs, quoted or not. The optional scheme word
		// is part of the kept prefix: without it "Authorization: Bearer <token>"
		// redacts the word "Bearer" and leaks the token.
		regexp.MustCompile(`(?i)(?P<key>\b(?:authorization|x-api-key|api[_-]?key|access_token|refresh_token|client_secret|password|secret)\b[\s]*[=:][\s]*"?(?:(?:bearer|basic)[\s]+)?)[^\s",;}&]{4,}`),
		"${key}[redacted]",
	},
	{
		// Google app passwords are 16 lowercase letters in four groups. This
		// also matches an ordinary run of four short words: over-redaction is
		// the accepted cost, since these are exactly the strings a mailbox
		// password looks like.
		regexp.MustCompile(`\b[a-z]{4}([ -]?[a-z]{4}){3}\b`),
		"[redacted]",
	},
	{
		// Connection-string passwords.
		regexp.MustCompile(`(?i)(?P<scheme>://[^:/@\s]+:)[^@/\s]+(?P<at>@)`),
		"${scheme}[redacted]${at}",
	},
	{
		// Bearer tokens, keeping the scheme word so the line still says what
		// was redacted.
		regexp.MustCompile(`(?i)(?P<bearer>\bbearer\s+)[a-z0-9._~+/-]{8,}=*`),
		"${bearer}[redacted]",
	},
	{
		regexp.MustCompile(`\bsk-[A-Za-z0-9_-]{10,}\b`),
		"[redacted]",
	},
}

// sensitiveKeys names the attribute and form-field keys whose value is secret
// material by definition. Content scanning cannot help here: the value
// "hunter2" on its own matches nothing, so the key has to carry the decision.
var sensitiveKeys = regexp.MustCompile(`(?i)password|passwd|passphrase|secret|api[_-]?key|apikey|access[_-]?key|token|credential|authorization|cookie|set-cookie|dsn|private[_-]?key|session[_-]?key|encryption[_-]?key|refresh|bearer`)

// IsSensitiveKey reports whether an attribute or field name implies secret
// material. Used by the log handler, which cannot see the surrounding text.
func IsSensitiveKey(key string) bool { return sensitiveKeys.MatchString(key) }

// Redact replaces likely secret material in s with a marker. Applied to every
// log message and error string that may have absorbed provider or model text.
//
// It is deliberately conservative: over-redaction costs an operator a little
// legibility, under-redaction leaks customer mailboxes.
func Redact(s string) string {
	for _, r := range redactRules {
		s = r.re.ReplaceAllString(s, r.replacement)
	}
	return s
}
