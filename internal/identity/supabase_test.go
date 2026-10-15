package identity

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/config"
)

const testSubject = "11111111-2222-3333-4444-555555555555"

func TestSupabaseTokenVerifierChecksJWTLocallyAndCachesJWKS(t *testing.T) {
	privateKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	var jwksCalls, authCalls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/auth/v1/.well-known/jwks.json":
			jwksCalls.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(testJWKS(privateKey))
		case "/auth/v1/user":
			authCalls.Add(1)
			if r.Header.Get("apikey") != "anon-key" || r.Header.Get("Authorization") == "" {
				t.Errorf("confirmation headers missing: %v", r.Header)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"` + testSubject + `","email":"person@example.com","email_confirmed_at":"2026-10-13T08:00:00Z","user_metadata":{"name":"Person Name"}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	verifier, err := NewSupabaseTokenVerifier(config.Auth{SupabaseURL: server.URL, SupabaseAnonKey: "anon-key"})
	if err != nil {
		t.Fatal(err)
	}
	token := signECDSA(t, privateKey, server.URL+"/auth/v1", jwt.MapClaims{
		"sub": testSubject, "email": "Person@Example.com", "role": "authenticated",
		"aud": "authenticated", "iat": time.Now().Unix(), "exp": time.Now().Add(time.Hour).Unix(),
		"user_metadata": map[string]any{"name": "Person Name"},
	})
	for range 2 {
		verified, err := verifier.VerifyToken(context.Background(), token)
		if err != nil {
			t.Fatalf("VerifyToken: %v", err)
		}
		if verified.Subject != testSubject || verified.Email != "person@example.com" || verified.DisplayName != "Person Name" {
			t.Fatalf("verified identity = %+v", verified)
		}
	}
	if got := jwksCalls.Load(); got != 1 {
		t.Fatalf("JWKS calls = %d after two token checks, want one cached discovery", got)
	}
	if got := authCalls.Load(); got != 0 {
		t.Fatalf("Auth user calls = %d during normal JWT checks, want zero", got)
	}

	if _, err := verifier.ConfirmIdentity(context.Background(), token, VerifiedToken{Subject: testSubject, Email: "person@example.com"}); err != nil {
		t.Fatalf("ConfirmIdentity for first profile link: %v", err)
	}
	if got := authCalls.Load(); got != 1 {
		t.Fatalf("Auth user calls = %d after first-link confirmation, want one", got)
	}
}

func TestSupabaseTokenVerifierRejectsInvalidClaims(t *testing.T) {
	privateKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	server := newJWKSServer(t, privateKey)
	defer server.Close()
	verifier, err := NewSupabaseTokenVerifier(config.Auth{SupabaseURL: server.URL, SupabaseAnonKey: "anon-key"})
	if err != nil {
		t.Fatal(err)
	}
	validClaims := func() jwt.MapClaims {
		return jwt.MapClaims{
			"sub": testSubject, "email": "person@example.com", "role": "authenticated",
			"aud": "authenticated", "iat": time.Now().Unix(), "exp": time.Now().Add(time.Hour).Unix(),
		}
	}
	for _, tc := range []struct {
		name   string
		mutate func(jwt.MapClaims)
	}{
		{name: "wrong issuer", mutate: func(c jwt.MapClaims) { c["iss"] = "https://attacker.example/auth/v1" }},
		{name: "wrong audience", mutate: func(c jwt.MapClaims) { c["aud"] = "anon" }},
		{name: "wrong role", mutate: func(c jwt.MapClaims) { c["role"] = "service_role" }},
		{name: "anonymous user", mutate: func(c jwt.MapClaims) { c["is_anonymous"] = true }},
		{name: "expired", mutate: func(c jwt.MapClaims) { c["exp"] = time.Now().Add(-time.Hour).Unix() }},
		{name: "bad subject", mutate: func(c jwt.MapClaims) { c["sub"] = "not-a-uuid" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			claims := validClaims()
			claims["iss"] = server.URL + "/auth/v1"
			tc.mutate(claims)
			if _, err := verifier.VerifyToken(context.Background(), signECDSA(t, privateKey, "", claims)); err == nil {
				t.Fatal("accepted invalid claims")
			}
		})
	}
}

func TestSupabaseTokenVerifierSupportsExplicitDevelopmentHS256Compatibility(t *testing.T) {
	secret := "development-only-secret-with-more-than-32-bytes"
	verifier, err := NewSupabaseTokenVerifier(config.Auth{
		SupabaseURL: "https://project.supabase.co", SupabaseAnonKey: "anon-key", SupabaseJWTSecret: secret,
	})
	if err != nil {
		t.Fatal(err)
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"iss": "https://project.supabase.co/auth/v1", "aud": "authenticated", "sub": testSubject,
		"email": "person@example.com", "role": "authenticated", "iat": time.Now().Unix(), "exp": time.Now().Add(time.Hour).Unix(),
	})
	signed, err := token.SignedString([]byte(secret))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := verifier.VerifyToken(context.Background(), signed); err != nil {
		t.Fatalf("legacy HS256 token rejected in explicit development compatibility mode: %v", err)
	}
	withoutSecret, err := NewSupabaseTokenVerifier(config.Auth{SupabaseURL: "https://project.supabase.co", SupabaseAnonKey: "anon-key"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := withoutSecret.VerifyToken(context.Background(), signed); err == nil {
		t.Fatal("accepted HS256 token without an explicitly configured secret")
	}
}

func TestNewSupabaseTokenVerifierRequiresConfiguration(t *testing.T) {
	if _, err := NewSupabaseTokenVerifier(config.Auth{}); err == nil {
		t.Fatal("accepted empty config")
	}
	if _, err := NewSupabaseTokenVerifier(config.Auth{SupabaseURL: "https://project.supabase.co"}); err == nil {
		t.Fatal("accepted missing anon key")
	}
}

func newJWKSServer(t *testing.T, key *ecdsa.PrivateKey) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/auth/v1/.well-known/jwks.json" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(testJWKS(key))
	}))
}

func testJWKS(key *ecdsa.PrivateKey) jwksDocument {
	x, y := make([]byte, 32), make([]byte, 32)
	key.X.FillBytes(x)
	key.Y.FillBytes(y)
	return jwksDocument{Keys: []jsonWebKey{{
		Kid: "test-key", Kty: "EC", Alg: "ES256", Use: "sig", Crv: "P-256",
		X: base64.RawURLEncoding.EncodeToString(x), Y: base64.RawURLEncoding.EncodeToString(y),
	}}}
}

func signECDSA(t *testing.T, key *ecdsa.PrivateKey, issuer string, claims jwt.MapClaims) string {
	t.Helper()
	if issuer != "" {
		claims["iss"] = issuer
	}
	token := jwt.NewWithClaims(jwt.SigningMethodES256, claims)
	token.Header["kid"] = "test-key"
	signed, err := token.SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	return signed
}
