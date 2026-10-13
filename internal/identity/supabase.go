package identity

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/clock"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/config"
)

// TokenVerifier turns a bearer assertion from outside this application into a
// verified identity. HTTP middleware depends on this interface, not on the
// concrete verifier, so AUTH_MODE can select the implementation at wiring time.
type TokenVerifier interface {
	VerifyToken(ctx context.Context, token string) (VerifiedToken, error)
}

// VerifiedToken is the subset of an external assertion this module acts on.
//
// Subject is the stable identifier and the only thing matched against
// users.auth_subject. Email is carried for provisioning, never for authorization:
// an address can be changed by its owner, a subject cannot.
type VerifiedToken struct {
	Subject   string
	Email     string
	Role      string
	ExpiresAt time.Time
	Issuer    string
}

type supabaseClaims struct {
	ExpiresAt int64  `json:"exp"`
	NotBefore *int64 `json:"nbf"`
	Issuer    string `json:"iss"`
	Subject   string `json:"sub"`
	Email     string `json:"email"`
	Role      string `json:"role"`
}

// SupabaseClockSkew is the tolerance accepted on exp. Clocks on serverless
// runtimes drift by seconds; refusing a token that is two seconds early turns an
// harmless skew into a login failure that looks like an outage.
const SupabaseClockSkew = 30 * time.Second

// supabaseAlgorithm is the only signature algorithm accepted. Accepting whatever
// the token header claims is the classic JWT vulnerability: an attacker writes
// "alg":"none", or swaps an HMAC key for a public-key one, and the verifier
// obligingly trusts the payload.
const supabaseAlgorithm = "HS256"

// SupabaseTokenVerifier verifies Supabase-issued HS256 JWTs against the project's
// JWT secret.
//
// Status: live verification is BLOCKED. No Supabase project exists for this
// deployment, so SUPABASE_URL and SUPABASE_JWT_SECRET are empty in .env and there
// is nothing to verify a real token against. The code is exercised by unit tests
// that sign tokens locally with the same algorithm and secret shape, and by an
// integration test that attaches a verified subject to a user row. Enabling
// AUTH_MODE=supabase for real additionally requires: a project, the project's JWT
// secret, matching email-confirmation policy, and a decision about whether
// Supabase Auth or this module owns refresh. Until then the app-mode session path
// (Service.Login / Authenticate / Logout) is the supported one.
//
// Implementation notes:
//   - The signature is checked before any claim is trusted, and the algorithm is
//     pinned rather than read from the header, for the reason above.
//   - The HMAC comparison is constant-time. A JWT MAC comparison that short-circuits
//     on the first differing byte is a byte-at-a-time oracle in principle; it costs
//     nothing to do it right here.
//   - iss must equal the project URL. Without that check a token minted by any
//     other deployment sharing the secret shape is accepted.
type SupabaseTokenVerifier struct {
	issuer string
	secret []byte
	skew   time.Duration
	clk    clock.Clock
}

// NewSupabaseTokenVerifier builds the verifier from process configuration.
//
// A missing URL or secret is reported as ErrVerifierNotConfigured, which is a
// condition a caller can decide about. AUTH_MODE=supabase on a deployment without
// a project must not stop the identity module from constructing: the app-mode
// session paths stay available, and the operator gets one clear error per
// verification instead of a boot failure.
func NewSupabaseTokenVerifier(auth config.Auth, clk clock.Clock) (*SupabaseTokenVerifier, error) {
	if !SupabaseReady(auth) {
		return nil, fmt.Errorf("identity: supabase verifier: SUPABASE_URL and SUPABASE_JWT_SECRET are required: %w", ErrVerifierNotConfigured)
	}
	if clk == nil {
		return nil, fmt.Errorf("identity: supabase verifier: %w", ErrInvalidInput)
	}
	return &SupabaseTokenVerifier{
		issuer: strings.TrimRight(auth.SupabaseURL, "/"),
		secret: []byte(auth.SupabaseJWT),
		skew:   SupabaseClockSkew,
		clk:    clk,
	}, nil
}

// SupabaseReady reports whether configuration carries what token verification
// needs. It exists so a wiring layer can choose a mode and log a deliberate
// degradation instead of discovering the gap on the first request.
func SupabaseReady(auth config.Auth) bool {
	return strings.TrimSpace(auth.SupabaseURL) != "" && strings.TrimSpace(auth.SupabaseJWT) != ""
}

// VerifyToken checks the signature and the time and issuer claims, then returns
// the assertion's subject.
func (v *SupabaseTokenVerifier) VerifyToken(ctx context.Context, token string) (VerifiedToken, error) {
	// The scheme name is case-insensitive; the token itself is not, so only the
	// prefix is folded and the remainder is passed through untouched.
	token = strings.TrimSpace(token)
	if len(token) >= 7 && strings.EqualFold(token[:7], "bearer ") {
		token = strings.TrimSpace(token[7:])
	}
	if token == "" {
		return VerifiedToken{}, fmt.Errorf("identity: verify supabase token: empty: %w", ErrInvalidToken)
	}

	header, claims, signingInput, signature, err := splitJWS(token)
	if err != nil {
		return VerifiedToken{}, err
	}

	if header.Alg != supabaseAlgorithm {
		return VerifiedToken{}, fmt.Errorf("identity: verify supabase token: algorithm %q is not %s: %w",
			header.Alg, supabaseAlgorithm, ErrInvalidToken)
	}

	mac := hmac.New(sha256.New, v.secret)
	_, _ = mac.Write(signingInput)
	if subtle.ConstantTimeCompare(mac.Sum(nil), signature) != 1 {
		return VerifiedToken{}, fmt.Errorf("identity: verify supabase token: signature mismatch: %w", ErrInvalidToken)
	}

	var tokenClaims supabaseClaims
	if err := json.Unmarshal(claims, &tokenClaims); err != nil {
		return VerifiedToken{}, fmt.Errorf("identity: verify supabase token: claims: %w", ErrInvalidToken)
	}
	now := v.clk.Now()
	if tokenClaims.ExpiresAt == 0 {
		return VerifiedToken{}, fmt.Errorf("identity: verify supabase token: expiry claim is missing: %w", ErrInvalidToken)
	}
	expiresAt := time.Unix(tokenClaims.ExpiresAt, 0).UTC()
	if now.After(expiresAt.Add(v.skew)) {
		return VerifiedToken{}, fmt.Errorf("identity: verify supabase token: expired: %w", ErrSessionExpired)
	}
	if tokenClaims.NotBefore != nil && now.Add(v.skew).Before(time.Unix(*tokenClaims.NotBefore, 0).UTC()) {
		return VerifiedToken{}, fmt.Errorf("identity: verify supabase token: not yet valid: %w", ErrInvalidToken)
	}
	iss := tokenClaims.Issuer
	if iss != v.issuer {
		return VerifiedToken{}, fmt.Errorf("identity: verify supabase token: issuer %q is not %q: %w",
			iss, v.issuer, ErrInvalidToken)
	}

	subject := tokenClaims.Subject
	if strings.TrimSpace(subject) == "" {
		return VerifiedToken{}, fmt.Errorf("identity: verify supabase token: no subject claim: %w", ErrInvalidToken)
	}
	return VerifiedToken{
		Subject:   subject,
		Email:     NormalizeEmail(tokenClaims.Email),
		Role:      tokenClaims.Role,
		ExpiresAt: expiresAt,
		Issuer:    iss,
	}, nil
}

// jwsHeader is the part of a JWS that decides how to verify it. Only alg is read;
// typ is ignored because Supabase sends several and none of them change the
// verification.
type jwsHeader struct {
	Alg string `json:"alg"`
	Typ string `json:"typ"`
}

// splitJWS decodes the three parts of a compact JWS. It returns the raw header and
// claims JSON plus the exact bytes the signature covers: re-serialising anything
// before verification is how a verifier starts trusting bytes the signer never
// signed.
func splitJWS(token string) (jwsHeader, []byte, []byte, []byte, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return jwsHeader{}, nil, nil, nil, fmt.Errorf("identity: token: expected 3 dot-separated parts, got %d: %w",
			len(parts), ErrInvalidToken)
	}
	headerBytes, err := decodeJWSPart(parts[0])
	if err != nil {
		return jwsHeader{}, nil, nil, nil, fmt.Errorf("identity: token header: %w", err)
	}
	claims, err := decodeJWSPart(parts[1])
	if err != nil {
		return jwsHeader{}, nil, nil, nil, fmt.Errorf("identity: token claims: %w", err)
	}
	signature, err := decodeJWSPart(parts[2])
	if err != nil {
		return jwsHeader{}, nil, nil, nil, fmt.Errorf("identity: token signature: %w", err)
	}

	var header jwsHeader
	if err := json.Unmarshal(headerBytes, &header); err != nil {
		return jwsHeader{}, nil, nil, nil, fmt.Errorf("identity: token header: %w", ErrInvalidToken)
	}
	// signingInput is parts[0] + "." + parts[1] as transmitted, not the decoded
	// JSON re-encoded: base64url has more than one spelling for some byte
	// sequences, and the MAC covers the spelling that arrived.
	return header, claims, []byte(parts[0] + "." + parts[1]), signature, nil
}

// decodeJWSPart accepts padded and unpadded base64url, because tooling produces
// both and rejecting one is a support ticket with no security content. A token
// that is neither is reported as ErrInvalidToken: callers must be able to answer
// 401 without inspecting an encoding error's text.
func decodeJWSPart(part string) ([]byte, error) {
	if part == "" {
		return nil, fmt.Errorf("empty part: %w", ErrInvalidToken)
	}
	raw, err := base64.RawURLEncoding.DecodeString(part)
	if err == nil {
		return raw, nil
	}
	padded, paddedErr := base64.URLEncoding.DecodeString(part)
	if paddedErr != nil {
		return nil, fmt.Errorf("not base64url: %w", ErrInvalidToken)
	}
	return padded, nil
}

// PrincipalForAssertion turns an externally verified subject into a Principal.
//
// The user row is attached on first sight and read from then on: a steady-state
// authenticated request must not write. Provisioning on every request would turn
// each page load into an upsert against users.
func (s *Service) PrincipalForAssertion(ctx context.Context, verified VerifiedToken) (Principal, error) {
	if strings.TrimSpace(verified.Subject) == "" {
		return Principal{}, fmt.Errorf("identity: principal from assertion: %w", ErrInvalidToken)
	}
	user, err := s.repo.GetUserByAuthSubject(ctx, s.queries, verified.Subject)
	if err != nil {
		if !errors.Is(err, ErrNotFound) {
			return Principal{}, err
		}
		if verified.Email == "" {
			return Principal{}, fmt.Errorf("identity: principal from assertion: unknown subject with no email claim: %w", ErrNotMember)
		}
		provisioned, err := NewUser(verified.Email, "", "", verified.Subject)
		if err != nil {
			return Principal{}, err
		}
		user, err = s.repo.UpsertUserByAuthSubject(ctx, s.queries, provisioned)
		if err != nil {
			return Principal{}, err
		}
	}
	if user.IsDisabled() {
		return Principal{}, fmt.Errorf("identity: principal from assertion: %w", ErrUserDisabled)
	}

	memberships, err := s.repo.ListMembershipsForUser(ctx, s.queries, user.ID)
	if err != nil {
		return Principal{}, err
	}
	// SessionID stays empty: no app-issued session backs this principal, so there
	// is nothing to revoke on logout. The external provider owns that decision.
	return NewPrincipal(user.ID, "", user.DisplayName, memberships), nil
}

// AuthenticateAssertion is the supabase-mode counterpart of Authenticate: verify
// the bearer JWT, then resolve the principal it asserts.
func (s *Service) AuthenticateAssertion(ctx context.Context, verifier TokenVerifier, token string) (Principal, error) {
	if verifier == nil {
		return Principal{}, fmt.Errorf("identity: authenticate assertion: %w", ErrVerifierNotConfigured)
	}
	verified, err := verifier.VerifyToken(ctx, token)
	if err != nil {
		return Principal{}, err
	}
	return s.PrincipalForAssertion(ctx, verified)
}

var (
	_ TokenVerifier = (*SupabaseTokenVerifier)(nil)
)
