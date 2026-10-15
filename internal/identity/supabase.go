package identity

import (
	"context"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/config"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

const (
	maxJWTBytes       = 16 << 10
	maxJWKSBytes      = 1 << 20
	jwksCacheDuration = 10 * time.Minute
)

// TokenVerifier verifies a bearer token and returns its signed identity claims.
type TokenVerifier interface {
	VerifyToken(ctx context.Context, token string) (VerifiedToken, error)
}

// VerifiedToken is the identity asserted by a verified access token. Email
// confirmation is checked against Auth only while first linking a profile.
type VerifiedToken struct {
	Subject     string
	Email       string
	DisplayName string
}

// SupabaseTokenVerifier verifies Supabase access tokens locally. Asymmetric
// ES256/RS256 keys are loaded from the project's JWKS endpoint and cached for
// ten minutes. The Auth user endpoint is only used for first-time identity
// linking, where the API must confirm the email before attaching a profile.
type SupabaseTokenVerifier struct {
	url       string
	issuer    string
	jwksURL   string
	anonKey   string
	legacyKey []byte
	client    *http.Client

	mu        sync.Mutex
	keys      map[string]cachedSigningKey
	fetchedAt time.Time
	refresh   chan struct{}
}

type cachedSigningKey struct {
	algorithm string
	key       any
}

type jwtClaims struct {
	Email        string         `json:"email"`
	Role         string         `json:"role"`
	IsAnonymous  bool           `json:"is_anonymous"`
	UserMetadata map[string]any `json:"user_metadata"`
	jwt.RegisteredClaims
}

type jwksDocument struct {
	Keys []jsonWebKey `json:"keys"`
}

type jsonWebKey struct {
	Kid string `json:"kid"`
	Kty string `json:"kty"`
	Alg string `json:"alg"`
	Use string `json:"use"`
	Crv string `json:"crv"`
	N   string `json:"n"`
	E   string `json:"e"`
	X   string `json:"x"`
	Y   string `json:"y"`
}

// NewSupabaseTokenVerifier constructs a verifier using the configured Supabase project.
func NewSupabaseTokenVerifier(auth config.Auth) (*SupabaseTokenVerifier, error) {
	baseURL := strings.TrimRight(strings.TrimSpace(auth.SupabaseURL), "/")
	if baseURL == "" || strings.TrimSpace(auth.SupabaseAnonKey) == "" {
		return nil, fmt.Errorf("identity: SUPABASE_URL and SUPABASE_ANON_KEY are required: %w", ErrVerifierNotConfigured)
	}
	return &SupabaseTokenVerifier{
		url:       baseURL,
		issuer:    baseURL + "/auth/v1",
		jwksURL:   baseURL + "/auth/v1/.well-known/jwks.json",
		anonKey:   auth.SupabaseAnonKey,
		legacyKey: []byte(auth.SupabaseJWTSecret),
		client:    &http.Client{Timeout: 5 * time.Second},
		keys:      make(map[string]cachedSigningKey),
	}, nil
}

func (v *SupabaseTokenVerifier) VerifyToken(ctx context.Context, token string) (VerifiedToken, error) {
	token = strings.TrimSpace(token)
	if strings.HasPrefix(strings.ToLower(token), "bearer ") {
		token = strings.TrimSpace(token[len("bearer "):])
	}
	if token == "" || len(token) > maxJWTBytes {
		return VerifiedToken{}, ErrInvalidToken
	}
	claims := new(jwtClaims)
	parsed, err := jwt.ParseWithClaims(token, claims, func(t *jwt.Token) (any, error) {
		alg := t.Method.Alg()
		switch alg {
		case jwt.SigningMethodHS256.Alg():
			if len(v.legacyKey) == 0 {
				return nil, ErrInvalidToken
			}
			return v.legacyKey, nil
		case jwt.SigningMethodES256.Alg(), jwt.SigningMethodRS256.Alg():
			kid, ok := t.Header["kid"].(string)
			if !ok || strings.TrimSpace(kid) == "" {
				return nil, ErrInvalidToken
			}
			return v.signingKey(ctx, kid, alg)
		default:
			return nil, ErrInvalidToken
		}
	},
		jwt.WithValidMethods(v.validMethods()),
		jwt.WithIssuer(v.issuer),
		jwt.WithAudience("authenticated"),
		jwt.WithExpirationRequired(),
		jwt.WithIssuedAt(),
		jwt.WithLeeway(30*time.Second),
	)
	if err != nil || parsed == nil || !parsed.Valid {
		if err != nil && !errors.Is(err, ErrInvalidToken) {
			// Key discovery failures are operational errors; malformed, expired or
			// incorrectly signed tokens remain ordinary authentication failures.
			var fetchErr *jwksFetchError
			if errors.As(err, &fetchErr) {
				return VerifiedToken{}, fetchErr
			}
		}
		return VerifiedToken{}, ErrInvalidToken
	}
	if claims.Role != "authenticated" || claims.IsAnonymous || ids.Validate(claims.Subject) != nil {
		return VerifiedToken{}, ErrInvalidToken
	}
	email := NormalizeEmail(claims.Email)
	if email == "" {
		return VerifiedToken{}, ErrInvalidToken
	}
	name, _ := claims.UserMetadata["name"].(string)
	if name == "" {
		name, _ = claims.UserMetadata["full_name"].(string)
	}
	return VerifiedToken{Subject: claims.Subject, Email: email, DisplayName: strings.TrimSpace(name)}, nil
}

func (v *SupabaseTokenVerifier) validMethods() []string {
	methods := []string{jwt.SigningMethodES256.Alg(), jwt.SigningMethodRS256.Alg()}
	if len(v.legacyKey) != 0 {
		methods = append(methods, jwt.SigningMethodHS256.Alg())
	}
	return methods
}

// ConfirmIdentity is deliberately separate from VerifyToken: known users are
// authenticated entirely from the JWT, while first-time linking performs one
// authoritative Auth lookup to enforce Supabase's email-confirmation policy.
func (v *SupabaseTokenVerifier) ConfirmIdentity(ctx context.Context, token string, expected VerifiedToken) (VerifiedToken, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, v.url+"/auth/v1/user", nil)
	if err != nil {
		return VerifiedToken{}, fmt.Errorf("identity: build Supabase identity confirmation request: %w", err)
	}
	req.Header.Set("apikey", v.anonKey)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := v.client.Do(req)
	if err != nil {
		return VerifiedToken{}, fmt.Errorf("identity: Supabase Auth unavailable during first identity link: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return VerifiedToken{}, ErrInvalidToken
	}
	if resp.StatusCode != http.StatusOK {
		return VerifiedToken{}, fmt.Errorf("identity: Supabase Auth returned status %d during first identity link", resp.StatusCode)
	}
	var user struct {
		ID               string         `json:"id"`
		Email            string         `json:"email"`
		EmailConfirmedAt *time.Time     `json:"email_confirmed_at"`
		UserMetadata     map[string]any `json:"user_metadata"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&user); err != nil {
		return VerifiedToken{}, fmt.Errorf("identity: decode Supabase identity confirmation: %w", err)
	}
	if user.ID != expected.Subject || NormalizeEmail(user.Email) != expected.Email {
		return VerifiedToken{}, ErrInvalidToken
	}
	if user.EmailConfirmedAt == nil {
		return VerifiedToken{}, ErrEmailUnconfirmed
	}
	name, _ := user.UserMetadata["name"].(string)
	if name == "" {
		name, _ = user.UserMetadata["full_name"].(string)
	}
	return VerifiedToken{Subject: user.ID, Email: NormalizeEmail(user.Email), DisplayName: strings.TrimSpace(name)}, nil
}

func (v *SupabaseTokenVerifier) signingKey(ctx context.Context, kid, algorithm string) (any, error) {
	for {
		v.mu.Lock()
		key, exists := v.keys[kid]
		fresh := !v.fetchedAt.IsZero() && time.Since(v.fetchedAt) < jwksCacheDuration
		if exists && key.algorithm == algorithm && fresh {
			v.mu.Unlock()
			return key.key, nil
		}
		if !exists && fresh {
			v.mu.Unlock()
			return nil, ErrInvalidToken
		}
		if pending := v.refresh; pending != nil {
			v.mu.Unlock()
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-pending:
				continue
			}
		}
		pending := make(chan struct{})
		v.refresh = pending
		v.mu.Unlock()

		keys, err := v.fetchJWKS(ctx)
		v.mu.Lock()
		if err == nil {
			v.keys = keys
			v.fetchedAt = time.Now()
		}
		v.refresh = nil
		close(pending)
		key, exists = v.keys[kid]
		v.mu.Unlock()
		if err != nil {
			return nil, &jwksFetchError{cause: err}
		}
		if !exists || key.algorithm != algorithm {
			return nil, ErrInvalidToken
		}
		return key.key, nil
	}
}

type jwksFetchError struct{ cause error }

func (e *jwksFetchError) Error() string { return "identity: signing key discovery unavailable" }
func (e *jwksFetchError) Unwrap() error { return e.cause }

func (v *SupabaseTokenVerifier) fetchJWKS(ctx context.Context) (map[string]cachedSigningKey, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, v.jwksURL, nil)
	if err != nil {
		return nil, fmt.Errorf("build JWKS request: %w", err)
	}
	resp, err := v.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch Supabase JWKS: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("supabase JWKS returned status %d", resp.StatusCode)
	}
	var document jwksDocument
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxJWKSBytes)).Decode(&document); err != nil {
		return nil, fmt.Errorf("decode Supabase JWKS: %w", err)
	}
	keys := make(map[string]cachedSigningKey, len(document.Keys))
	for _, raw := range document.Keys {
		if raw.Kid == "" || (raw.Use != "" && raw.Use != "sig") {
			continue
		}
		key, alg, err := parsePublicJWK(raw)
		if err != nil {
			continue
		}
		if raw.Alg != "" && raw.Alg != alg {
			continue
		}
		keys[raw.Kid] = cachedSigningKey{algorithm: alg, key: key}
	}
	if len(keys) == 0 {
		return nil, errors.New("supabase JWKS contains no supported asymmetric signing keys")
	}
	return keys, nil
}

func parsePublicJWK(jwk jsonWebKey) (any, string, error) {
	switch jwk.Kty {
	case "RSA":
		nBytes, err := base64.RawURLEncoding.DecodeString(jwk.N)
		if err != nil || len(nBytes) == 0 {
			return nil, "", errors.New("invalid RSA modulus")
		}
		eBytes, err := base64.RawURLEncoding.DecodeString(jwk.E)
		if err != nil || len(eBytes) == 0 || len(eBytes) > 4 {
			return nil, "", errors.New("invalid RSA exponent")
		}
		exponent := 0
		for _, b := range eBytes {
			exponent = exponent<<8 | int(b)
		}
		if exponent < 3 || exponent%2 == 0 {
			return nil, "", errors.New("invalid RSA exponent")
		}
		key := &rsa.PublicKey{N: new(big.Int).SetBytes(nBytes), E: exponent}
		if key.N.BitLen() < 2048 {
			return nil, "", errors.New("RSA signing key is too small")
		}
		return key, jwt.SigningMethodRS256.Alg(), nil
	case "EC":
		if jwk.Crv != "P-256" {
			return nil, "", errors.New("unsupported elliptic curve")
		}
		xBytes, err := base64.RawURLEncoding.DecodeString(jwk.X)
		if err != nil || len(xBytes) != 32 {
			return nil, "", errors.New("invalid EC x coordinate")
		}
		yBytes, err := base64.RawURLEncoding.DecodeString(jwk.Y)
		if err != nil || len(yBytes) != 32 {
			return nil, "", errors.New("invalid EC y coordinate")
		}
		point := make([]byte, 1+len(xBytes)+len(yBytes))
		point[0] = 4
		copy(point[1:], xBytes)
		copy(point[1+len(xBytes):], yBytes)
		validated, err := ecdh.P256().NewPublicKey(point)
		if err != nil {
			return nil, "", errors.New("EC public key is not on P-256")
		}
		curveParameters, err := asn1.Marshal(asn1.ObjectIdentifier{1, 2, 840, 10045, 3, 1, 7})
		if err != nil {
			return nil, "", fmt.Errorf("encode P-256 key parameters: %w", err)
		}
		spki, err := asn1.Marshal(struct {
			Algorithm        pkix.AlgorithmIdentifier
			SubjectPublicKey asn1.BitString
		}{
			Algorithm: pkix.AlgorithmIdentifier{
				Algorithm:  asn1.ObjectIdentifier{1, 2, 840, 10045, 2, 1},
				Parameters: asn1.RawValue{FullBytes: curveParameters},
			},
			SubjectPublicKey: asn1.BitString{Bytes: validated.Bytes(), BitLength: len(validated.Bytes()) * 8},
		})
		if err != nil {
			return nil, "", fmt.Errorf("encode P-256 public key: %w", err)
		}
		parsed, err := x509.ParsePKIXPublicKey(spki)
		if err != nil {
			return nil, "", fmt.Errorf("parse P-256 public key: %w", err)
		}
		key, ok := parsed.(*ecdsa.PublicKey)
		if !ok {
			return nil, "", errors.New("parsed P-256 key has unexpected type")
		}
		return key, jwt.SigningMethodES256.Alg(), nil
	default:
		return nil, "", errors.New("unsupported JWK type")
	}
}

// ConfirmIdentity is an optional verifier capability used for new profile links.
type identityConfirmer interface {
	ConfirmIdentity(ctx context.Context, token string, expected VerifiedToken) (VerifiedToken, error)
}

// PrincipalForAssertion resolves a verified external identity to local workspace access.
func (s *Service) PrincipalForAssertion(ctx context.Context, verified VerifiedToken) (Principal, error) {
	if strings.TrimSpace(verified.Subject) == "" || strings.TrimSpace(verified.Email) == "" {
		return Principal{}, ErrInvalidToken
	}
	user, err := s.repo.GetUserByAuthSubject(ctx, s.queries, verified.Subject)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return Principal{}, err
	}
	if errors.Is(err, ErrNotFound) {
		user, err = s.resolveVerifiedIdentity(ctx, verified)
		if err != nil {
			return Principal{}, err
		}
	}
	if user.IsDisabled() {
		return Principal{}, ErrUserDisabled
	}
	memberships, err := s.repo.ListMembershipsForUser(ctx, s.queries, user.ID)
	if err != nil {
		return Principal{}, err
	}
	return NewPrincipal(user.ID, user.DisplayName, memberships), nil
}

func (s *Service) resolveVerifiedIdentity(ctx context.Context, verified VerifiedToken) (User, error) {
	legacy, err := s.repo.GetUserByEmail(ctx, s.queries, verified.Email)
	if err == nil {
		if legacy.AuthSubject != "" {
			if legacy.AuthSubject == verified.Subject {
				return legacy, nil
			}
			return User{}, ErrAuthLinkConflict
		}
		if legacy.IsDisabled() {
			return User{}, ErrUserDisabled
		}
		linked, err := s.repo.LinkUserByVerifiedEmail(ctx, s.queries, verified.Email, verified.Subject, verified.DisplayName)
		if err == nil {
			return linked, nil
		}
		if !errors.Is(err, ErrNotFound) {
			return User{}, err
		}
		// Another request may have claimed the profile while this one waited for
		// its row lock. Accept only the same subject after that race.
		linked, err = s.repo.GetUserByAuthSubject(ctx, s.queries, verified.Subject)
		if err == nil {
			return linked, nil
		}
		if !errors.Is(err, ErrNotFound) {
			return User{}, err
		}
		return User{}, ErrAuthLinkConflict
	}
	if !errors.Is(err, ErrNotFound) {
		return User{}, err
	}
	provisioned, err := NewUser(verified.Email, verified.DisplayName, verified.Subject)
	if err != nil {
		return User{}, err
	}
	return s.repo.UpsertUserByAuthSubject(ctx, s.queries, provisioned)
}

func (s *Service) AuthenticateAssertion(ctx context.Context, verifier TokenVerifier, token string) (Principal, error) {
	if verifier == nil {
		return Principal{}, ErrVerifierNotConfigured
	}
	verified, err := verifier.VerifyToken(ctx, token)
	if err != nil {
		return Principal{}, err
	}
	_, err = s.repo.GetUserByAuthSubject(ctx, s.queries, verified.Subject)
	if errors.Is(err, ErrNotFound) {
		if confirmer, ok := verifier.(identityConfirmer); ok {
			verified, err = confirmer.ConfirmIdentity(ctx, token, verified)
			if err != nil {
				return Principal{}, err
			}
		}
	} else if err != nil {
		return Principal{}, err
	}
	return s.PrincipalForAssertion(ctx, verified)
}

var _ TokenVerifier = (*SupabaseTokenVerifier)(nil)
