package website

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"time"
	"unicode/utf8"
)

var ErrInvalidIdentityClaim = errors.New("website: invalid signed identity claim")

// IdentityClaim is a short-lived, host-signed identity assertion.
type IdentityClaim struct {
	ExternalID string `json:"external_id"`
	Email      string `json:"email,omitempty"`
	Name       string `json:"name,omitempty"`
	ExpiresAt  int64  `json:"expires_at"`
}

// VerifyIdentityClaim authenticates a base64url JSON claim and enforces its
// five-minute maximum lifetime.
func VerifyIdentityClaim(encoded, signature, secret string, now time.Time) (IdentityClaim, error) {
	if encoded == "" || len(encoded) > 8192 || len(signature) != 64 || secret == "" {
		return IdentityClaim{}, ErrInvalidIdentityClaim
	}
	sig, err := hex.DecodeString(signature)
	if err != nil {
		return IdentityClaim{}, ErrInvalidIdentityClaim
	}
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(encoded))
	if !hmac.Equal(sig, mac.Sum(nil)) {
		return IdentityClaim{}, ErrInvalidIdentityClaim
	}
	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return IdentityClaim{}, ErrInvalidIdentityClaim
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var claim IdentityClaim
	if decoder.Decode(&claim) != nil || !errors.Is(decoder.Decode(new(any)), io.EOF) {
		return IdentityClaim{}, ErrInvalidIdentityClaim
	}
	if claim.ExternalID == "" || len(claim.ExternalID) > 200 || !utf8.ValidString(claim.ExternalID) || strings.ContainsAny(claim.ExternalID, "\x00\r\n") || len(claim.Email) > 254 || len(claim.Name) > 160 || !utf8.ValidString(claim.Name) || strings.ContainsAny(claim.Name, "\x00\r\n") {
		return IdentityClaim{}, ErrInvalidIdentityClaim
	}
	expires := time.Unix(claim.ExpiresAt, 0)
	if claim.ExpiresAt == 0 || !expires.After(now) || expires.After(now.Add(5*time.Minute)) {
		return IdentityClaim{}, ErrInvalidIdentityClaim
	}
	return claim, nil
}
