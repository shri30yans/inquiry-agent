package identity

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/clock"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/config"
)

// Live Supabase verification is BLOCKED: this deployment has no Supabase project,
// so there is no real token to verify against. These tests sign tokens locally
// with the same HS256 construction and secret shape Supabase uses, which is what
// pins the verifier's behaviour until a project exists.

const (
	testIssuer    = "https://test-project.supabase.co"
	testJWTSecret = "local-test-jwt-secret-not-a-real-project-key"
)

func testClock() clock.Clock {
	return clock.NewFake(time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC))
}

func testVerifier(t *testing.T) *SupabaseTokenVerifier {
	t.Helper()
	v, err := NewSupabaseTokenVerifier(config.Auth{
		Mode:        config.AuthModeSupabase,
		SupabaseURL: testIssuer,
		SupabaseJWT: testJWTSecret,
	}, testClock())
	if err != nil {
		t.Fatalf("NewSupabaseTokenVerifier: %v", err)
	}
	return v
}

// encodeJWSPart renders one JWT part, matching the unpadded base64url form
// Supabase emits.
func encodeJWSPart(raw []byte) string {
	return base64.RawURLEncoding.EncodeToString(raw)
}

func signJWTWith(t *testing.T, secret string, header map[string]any, claims map[string]any) string {
	t.Helper()
	head, err := json.Marshal(header)
	if err != nil {
		t.Fatalf("marshal header: %v", err)
	}
	body, err := json.Marshal(claims)
	if err != nil {
		t.Fatalf("marshal claims: %v", err)
	}
	signingInput := encodeJWSPart(head) + "." + encodeJWSPart(body)
	mac := hmac.New(sha256.New, []byte(secret))
	if _, err := mac.Write([]byte(signingInput)); err != nil {
		t.Fatalf("hmac write: %v", err)
	}
	return signingInput + "." + encodeJWSPart(mac.Sum(nil))
}

func defaultHeader() map[string]any {
	return map[string]any{"alg": "HS256", "typ": "JWT"}
}

// testExpiry is one hour after the fake clock, so a token built from it is
// comfortably inside its window.
func testExpiry() time.Time {
	return time.Date(2026, 3, 1, 13, 0, 0, 0, time.UTC)
}

func validClaims() map[string]any {
	return map[string]any{
		"sub":   "11111111-2222-3333-4444-555555555555",
		"email": "Operator@Example.com",
		"role":  "authenticated",
		"iss":   testIssuer,
		"aud":   "authenticated",
		"exp":   testExpiry().Unix(),
	}
}

func TestSupabaseVerifierAcceptsValidToken(t *testing.T) {
	v := testVerifier(t)
	token := signJWTWith(t, testJWTSecret, defaultHeader(), validClaims())

	verified, err := v.VerifyToken(context.Background(), token)
	if err != nil {
		t.Fatalf("VerifyToken: %v", err)
	}
	if verified.Subject != "11111111-2222-3333-4444-555555555555" {
		t.Errorf("Subject = %q", verified.Subject)
	}
	if verified.Email != "operator@example.com" {
		t.Errorf("Email = %q, want the normalized form", verified.Email)
	}
	if verified.Role != "authenticated" {
		t.Errorf("Role = %q", verified.Role)
	}
	if verified.Issuer != testIssuer {
		t.Errorf("Issuer = %q", verified.Issuer)
	}
	if got, want := verified.ExpiresAt, testExpiry(); !got.Equal(want) {
		t.Errorf("ExpiresAt = %v, want %v", got, want)
	}
	// The scheme name on an Authorization header is case-insensitive.
	prefixed, err := v.VerifyToken(context.Background(), "BeArEr "+token)
	if err != nil {
		t.Fatalf("VerifyToken with a bearer prefix: %v", err)
	}
	if prefixed.Subject != verified.Subject {
		t.Fatal("prefixed token resolved to a different subject")
	}
}

func TestSupabaseVerifierRejects(t *testing.T) {
	v := testVerifier(t)
	ctx := context.Background()

	tampered := func(mutate func(map[string]any)) string {
		claims := validClaims()
		mutate(claims)
		return signJWTWith(t, testJWTSecret, defaultHeader(), claims)
	}
	// Re-sign the payload but keep the original signature: exactly what an
	// attacker who can edit the token but not the secret produces.
	reusedSignature := func(mutate func(map[string]any)) string {
		token := signJWTWith(t, testJWTSecret, defaultHeader(), validClaims())
		parts := strings.Split(token, ".")
		var claims map[string]any
		if err := json.Unmarshal(mustDecode(t, parts[1]), &claims); err != nil {
			t.Fatalf("unmarshal claims: %v", err)
		}
		mutate(claims)
		body, err := json.Marshal(claims)
		if err != nil {
			t.Fatalf("marshal claims: %v", err)
		}
		return parts[0] + "." + encodeJWSPart(body) + "." + parts[2]
	}

	cases := []struct {
		name      string
		token     string
		wantError error
	}{
		{"empty", "", ErrInvalidToken},
		{"bearer prefix only", "Bearer ", ErrInvalidToken},
		{"two parts", "a.b", ErrInvalidToken},
		{"four parts", "a.b.c.d", ErrInvalidToken},
		{"not base64", "!!!.???.###", ErrInvalidToken},
		{"header is not json", encodeJWSPart([]byte("nope")) + "." + encodeJWSPart([]byte("{}")) + ".c2ln", ErrInvalidToken},
		{"claims are not json", encodeJWSPart([]byte(`{"alg":"HS256"}`)) + ".bm9wZQ.c2ln", ErrInvalidToken},
		{"wrong secret", signJWTWith(t, "a-different-secret", defaultHeader(), validClaims()), ErrInvalidToken},
		{"signature stripped", stripLastByte(signJWTWith(t, testJWTSecret, defaultHeader(), validClaims())), ErrInvalidToken},
		{"alg none", signJWTWith(t, testJWTSecret, map[string]any{"alg": "none", "typ": "JWT"}, validClaims()), ErrInvalidToken},
		{"alg HS512", signJWTWith(t, testJWTSecret, map[string]any{"alg": "HS512", "typ": "JWT"}, validClaims()), ErrInvalidToken},
		{"alg missing", signJWTWith(t, testJWTSecret, map[string]any{"typ": "JWT"}, validClaims()), ErrInvalidToken},
		{"expired", tampered(func(c map[string]any) {
			c["exp"] = time.Date(2026, 3, 1, 11, 0, 0, 0, time.UTC).Unix()
		}), ErrSessionExpired},
		{"no exp", tampered(func(c map[string]any) { delete(c, "exp") }), ErrInvalidToken},
		{"exp is a string", tampered(func(c map[string]any) { c["exp"] = "1771041600" }), ErrInvalidToken},
		{"no sub", tampered(func(c map[string]any) { delete(c, "sub") }), ErrInvalidToken},
		{"blank sub", tampered(func(c map[string]any) { c["sub"] = "  " }), ErrInvalidToken},
		{"sub is not a string", tampered(func(c map[string]any) { c["sub"] = 42 }), ErrInvalidToken},
		{"wrong issuer", tampered(func(c map[string]any) { c["iss"] = "https://other-project.supabase.co" }), ErrInvalidToken},
		{"no issuer", tampered(func(c map[string]any) { delete(c, "iss") }), ErrInvalidToken},
		{"not yet valid", tampered(func(c map[string]any) {
			c["nbf"] = time.Date(2026, 3, 1, 14, 0, 0, 0, time.UTC).Unix()
		}), ErrInvalidToken},
		{"payload edited under the original signature", reusedSignature(func(c map[string]any) {
			c["sub"] = "99999999-8888-7777-6666-555555555555"
		}), ErrInvalidToken},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			verified, err := v.VerifyToken(ctx, tc.token)
			if err == nil {
				t.Fatalf("VerifyToken accepted %q, returned %+v", tc.token, verified)
			}
			if !errors.Is(err, tc.wantError) {
				t.Fatalf("error = %v, want %v", err, tc.wantError)
			}
			if verified.Subject != "" {
				t.Errorf("a rejected token still yielded subject %q", verified.Subject)
			}
		})
	}
}

// TestSupabaseVerifierAcceptsClockSkew documents the boundary: expiring during a
// skew window is tolerated, expiring well before now is not.
func TestSupabaseVerifierAcceptsClockSkew(t *testing.T) {
	v := testVerifier(t)
	ctx := context.Background()

	justExpired := validClaims()
	justExpired["exp"] = time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC).Add(-10 * time.Second).Unix()
	if _, err := v.VerifyToken(ctx, signJWTWith(t, testJWTSecret, defaultHeader(), justExpired)); err != nil {
		t.Fatalf("a token 10s past expiry was rejected inside the %s skew window: %v", SupabaseClockSkew, err)
	}

	longExpired := validClaims()
	longExpired["exp"] = time.Date(2026, 3, 1, 11, 59, 0, 0, time.UTC).Unix()
	if _, err := v.VerifyToken(ctx, signJWTWith(t, testJWTSecret, defaultHeader(), longExpired)); !errors.Is(err, ErrSessionExpired) {
		t.Fatalf("a token a minute past expiry: err = %v, want ErrSessionExpired", err)
	}
}

func TestSupabaseVerifierConfiguredForm(t *testing.T) {
	// AUTH_MODE=supabase without a project is a configuration state the caller can
	// decide about, not a panic and not a verifier that trusts everything.
	if SupabaseReady(config.Auth{SupabaseURL: testIssuer}) {
		t.Error("SupabaseReady true with no JWT secret")
	}
	if SupabaseReady(config.Auth{SupabaseJWT: testJWTSecret}) {
		t.Error("SupabaseReady true with no URL")
	}
	if !SupabaseReady(config.Auth{SupabaseURL: testIssuer + "/", SupabaseJWT: testJWTSecret}) {
		t.Error("SupabaseReady false with both set")
	}
	v, err := NewSupabaseTokenVerifier(config.Auth{Mode: config.AuthModeSupabase}, testClock())
	if !errors.Is(err, ErrVerifierNotConfigured) {
		t.Fatalf("err = %v, want ErrVerifierNotConfigured", err)
	}
	if v != nil {
		t.Fatal("a verifier was returned for an unconfigured deployment")
	}
	if _, err := NewSupabaseTokenVerifier(config.Auth{SupabaseURL: testIssuer, SupabaseJWT: testJWTSecret}, nil); err == nil {
		t.Error("a verifier was built without a clock")
	}
}

// TestSupabaseTrailingSlashIssuer: the project URL is configured with and without
// a trailing slash, and Supabase's iss never carries one. Normalizing here means a
// copy-paste from the dashboard cannot fail every login.
func TestSupabaseTrailingSlashIssuer(t *testing.T) {
	v, err := NewSupabaseTokenVerifier(config.Auth{SupabaseURL: testIssuer + "/", SupabaseJWT: testJWTSecret}, testClock())
	if err != nil {
		t.Fatalf("NewSupabaseTokenVerifier: %v", err)
	}
	if _, err := v.VerifyToken(context.Background(), signJWTWith(t, testJWTSecret, defaultHeader(), validClaims())); err != nil {
		t.Fatalf("issuer normalization failed: %v", err)
	}
}

// stripLastByte flips the final character of the signature, which is what a
// one-bit edit of a token looks like on the wire.
func stripLastByte(token string) string {
	last := token[len(token)-1]
	if last == 'A' {
		return token[:len(token)-1] + "B"
	}
	return token[:len(token)-1] + "A"
}

func mustDecode(t *testing.T, s string) []byte {
	t.Helper()
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		t.Fatalf("decode %q: %v", s, err)
	}
	return raw
}
