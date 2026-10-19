package identity

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

type identityConfirmer interface {
	ConfirmIdentity(context.Context, string, VerifiedToken) (VerifiedToken, error)
}

// AuthenticatedUser is the small local profile view needed by token authentication.
type AuthenticatedUser struct {
	ID          string
	DisplayName string
	Disabled    bool
}

// AssertionStore is the account boundary used while resolving verified tokens.
type AssertionStore interface {
	UserByAuthSubject(context.Context, string) (AuthenticatedUser, error)
	ResolveVerifiedIdentity(context.Context, VerifiedToken) (AuthenticatedUser, error)
	PrincipalForUser(context.Context, string) (Principal, error)
}

type Service struct {
	store AssertionStore
}

func NewService(store AssertionStore) (*Service, error) {
	if store == nil {
		return nil, fmt.Errorf("identity: assertion store required: %w", ErrInvalidInput)
	}
	return &Service{store: store}, nil
}

// PrincipalForAssertion resolves a verified external identity to local workspace access.
func (s *Service) PrincipalForAssertion(ctx context.Context, verified VerifiedToken) (Principal, error) {
	if strings.TrimSpace(verified.Subject) == "" || strings.TrimSpace(verified.Email) == "" {
		return Principal{}, ErrInvalidToken
	}
	user, err := s.store.UserByAuthSubject(ctx, verified.Subject)
	if errors.Is(err, ErrNotFound) {
		user, err = s.store.ResolveVerifiedIdentity(ctx, verified)
	}
	if err != nil {
		return Principal{}, err
	}
	if user.Disabled {
		return Principal{}, ErrUserDisabled
	}
	return s.store.PrincipalForUser(ctx, user.ID)
}

// AuthenticateAssertion verifies a bearer token before resolving its principal.
func (s *Service) AuthenticateAssertion(ctx context.Context, verifier TokenVerifier, token string) (Principal, error) {
	if verifier == nil {
		return Principal{}, ErrVerifierNotConfigured
	}
	verified, err := verifier.VerifyToken(ctx, token)
	if err != nil {
		return Principal{}, err
	}
	_, err = s.store.UserByAuthSubject(ctx, verified.Subject)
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
