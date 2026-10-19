package website

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"testing"
	"time"
)

func TestVerifyIdentityClaim(t *testing.T) {
	now := time.Date(2026, 10, 16, 10, 0, 0, 0, time.UTC)
	encoded, signature := signTestClaim(t, "secret", map[string]any{
		"external_id": "member-42", "email": "member@example.test", "name": "Member", "expires_at": now.Add(2 * time.Minute).Unix(),
	})
	claim, err := VerifyIdentityClaim(encoded, signature, "secret", now)
	if err != nil || claim.ExternalID != "member-42" || claim.Email != "member@example.test" || claim.Name != "Member" {
		t.Fatalf("valid claim = (%+v, %v)", claim, err)
	}
	if _, err := VerifyIdentityClaim(encoded, signature, "secret", now.Add(3*time.Minute)); err == nil {
		t.Fatal("expired claim was accepted")
	}
	if _, err := VerifyIdentityClaim(encoded, signature, "secret", now.Add(-6*time.Minute)); err == nil {
		t.Fatal("claim with more than five minutes remaining was accepted")
	}
	if _, err := VerifyIdentityClaim(encoded, signature, "wrong secret", now); err == nil {
		t.Fatal("claim signed by another channel secret was accepted")
	}

	encoded, signature = signTestClaim(t, "secret", map[string]any{
		"external_id": "member-42", "expires_at": now.Add(time.Minute).Unix(), "nonce": "obsolete replay field",
	})
	if _, err := VerifyIdentityClaim(encoded, signature, "secret", now); err == nil {
		t.Fatal("unknown legacy claim fields were accepted")
	}
}

func signTestClaim(t *testing.T, secret string, value any) (string, string) {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	encoded := base64.RawURLEncoding.EncodeToString(raw)
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(encoded))
	return encoded, hex.EncodeToString(mac.Sum(nil))
}
