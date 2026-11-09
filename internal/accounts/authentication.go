package accounts

import (
	"context"
	"errors"

	"github.com/zyphrlabs/inquiry-agent/internal/identity"
)

func (s *Service) UserByAuthSubject(ctx context.Context, subject string) (identity.AuthenticatedUser, error) {
	user, err := s.repo.GetUserByAuthSubject(ctx, s.queries, subject)
	if errors.Is(err, ErrNotFound) {
		return identity.AuthenticatedUser{}, identity.ErrNotFound
	}
	if err != nil {
		return identity.AuthenticatedUser{}, err
	}
	return authenticatedUser(user), nil
}

func (s *Service) ResolveVerifiedIdentity(ctx context.Context, verified identity.VerifiedToken) (identity.AuthenticatedUser, error) {
	legacy, err := s.repo.GetUserByEmail(ctx, s.queries, verified.Email)
	if err == nil {
		if legacy.AuthSubject != "" {
			if legacy.AuthSubject == verified.Subject {
				return authenticatedUser(legacy), nil
			}
			return identity.AuthenticatedUser{}, identity.ErrAuthLinkConflict
		}
		if legacy.IsDisabled() {
			return identity.AuthenticatedUser{}, identity.ErrUserDisabled
		}
		linked, err := s.repo.LinkUserByVerifiedEmail(ctx, s.queries, verified.Email, verified.Subject, verified.DisplayName)
		if err == nil {
			return authenticatedUser(linked), nil
		}
		if !errors.Is(err, ErrNotFound) {
			return identity.AuthenticatedUser{}, err
		}
		linked, err = s.repo.GetUserByAuthSubject(ctx, s.queries, verified.Subject)
		if err == nil {
			return authenticatedUser(linked), nil
		}
		if !errors.Is(err, ErrNotFound) {
			return identity.AuthenticatedUser{}, err
		}
		return identity.AuthenticatedUser{}, identity.ErrAuthLinkConflict
	}
	if !errors.Is(err, ErrNotFound) {
		return identity.AuthenticatedUser{}, err
	}
	user, err := NewUser(verified.Email, verified.DisplayName, verified.Subject)
	if err != nil {
		return identity.AuthenticatedUser{}, err
	}
	created, err := s.repo.UpsertUserByAuthSubject(ctx, s.queries, user)
	if err != nil {
		return identity.AuthenticatedUser{}, err
	}
	return authenticatedUser(created), nil
}

func (s *Service) PrincipalForUser(ctx context.Context, userID string) (identity.Principal, error) {
	return s.Principal(ctx, userID)
}

func authenticatedUser(user User) identity.AuthenticatedUser {
	return identity.AuthenticatedUser{ID: user.ID, DisplayName: user.DisplayName, Disabled: user.IsDisabled()}
}
