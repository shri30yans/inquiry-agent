package accounts

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/zyphrlabs/inquiry-agent/internal/identity"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

func selectableAccountStatus(status OrgStatus) bool {
	return status == OrgStatusDraft || status == OrgStatusActive
}

// AccountSession is the current account selected for a signed-in person and a
// fresh authorization snapshot. Organization remains the internal tenant row;
// product-facing callers can call it an account.
type AccountSession struct {
	Principal  identity.Principal
	Account    Organization
	Membership Membership
	Created    bool
}

// EnsureAccount resolves the stable default account for an authenticated user.
// It treats the supplied principal as an identity hint only: its membership map
// may have been built before a concurrent tab or membership change. The user
// row serializes concurrent provisioning requests; membership and mapping are
// always re-read after that lock is acquired.
func (s *Service) EnsureAccount(ctx context.Context, stale identity.Principal) (AccountSession, error) {
	if strings.TrimSpace(stale.UserID) == "" {
		return AccountSession{}, fmt.Errorf("identity: ensure account: user id required: %w", ErrInvalidInput)
	}
	return s.ensureAccount(ctx, stale.UserID, actorForPrincipal(stale))
}

func (s *Service) ensureAccount(ctx context.Context, userID string, actor Actor) (AccountSession, error) {
	var result AccountSession
	created := false
	err := s.transactions.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		user, err := s.repo.LockUserForAccount(ctx, tx, userID)
		if err != nil {
			return err
		}
		if user.IsDisabled() {
			return identity.ErrUserDisabled
		}

		var membership Membership
		var account Organization
		mappedOrgID, err := s.repo.DefaultAccountOrg(ctx, tx, user.ID)
		switch {
		case err == nil:
			membership, account, err = s.lockAccount(ctx, tx, user.ID, mappedOrgID)
			if err != nil {
				return err
			}
		case !errors.Is(err, ErrNotFound):
			return err
		default:
			membership, account, err = s.repo.LockPreferredAccountMembership(ctx, tx, user.ID)
			if err == nil {
				if err := s.repo.InsertUserAccount(ctx, tx, user.ID, account.ID); err != nil {
					return err
				}
			} else if errors.Is(err, ErrNotFound) {
				blockedByHistory, suspended, stateErr := s.repo.AccountHistoryState(ctx, tx, user.ID)
				if stateErr != nil {
					return stateErr
				}
				if suspended {
					return ErrOrgInactive
				}
				if blockedByHistory {
					return ErrNotMember
				}
				membership, account, err = s.createAccount(ctx, tx, user, actor)
				if err != nil {
					return err
				}
				if err := s.repo.InsertUserAccount(ctx, tx, user.ID, account.ID); err != nil {
					return err
				}
				created = true
			} else {
				return err
			}
		}

		memberships, err := s.repo.ListMembershipsForUser(ctx, tx, user.ID)
		if err != nil {
			return err
		}
		result = AccountSession{
			Principal:  principalForMemberships(user.ID, user.DisplayName, memberships),
			Account:    account,
			Membership: membership,
			Created:    created,
		}
		return nil
	})
	if err != nil {
		return AccountSession{}, err
	}
	return result, nil
}

// ReadAccount returns the mapped account without provisioning or changing the
// user's selection. An absent mapping is a normal ErrNotFound for legacy and
// invitation flows that have not completed account onboarding yet.
func (s *Service) ReadAccount(ctx context.Context, p identity.Principal) (AccountSession, error) {
	if strings.TrimSpace(p.UserID) == "" {
		return AccountSession{}, fmt.Errorf("identity: read account: user id required: %w", ErrInvalidInput)
	}
	user, err := s.repo.GetUser(ctx, s.queries, p.UserID)
	if err != nil {
		return AccountSession{}, err
	}
	if user.IsDisabled() {
		return AccountSession{}, identity.ErrUserDisabled
	}
	orgID, err := s.repo.DefaultAccountOrg(ctx, s.queries, user.ID)
	if err != nil {
		return AccountSession{}, err
	}
	membership, err := s.repo.GetMembership(ctx, s.queries, orgID, user.ID)
	if err != nil {
		if errors.Is(err, ErrNotMember) {
			return AccountSession{}, ErrNotMember
		}
		return AccountSession{}, err
	}
	account, err := s.repo.GetOrganization(ctx, s.queries, orgID)
	if err != nil {
		return AccountSession{}, err
	}
	if !membership.IsActive() {
		return AccountSession{}, ErrNotMember
	}
	if !selectableAccountStatus(account.Status) {
		return AccountSession{}, ErrOrgInactive
	}
	memberships, err := s.repo.ListMembershipsForUser(ctx, s.queries, user.ID)
	if err != nil {
		return AccountSession{}, err
	}
	return AccountSession{Principal: principalForMemberships(user.ID, user.DisplayName, memberships), Account: account, Membership: membership}, nil
}

// CurrentAccount is the read-only account projection used by session endpoints.
// It has the same semantics as ReadAccount; the name matches the API concept.
func (s *Service) CurrentAccount(ctx context.Context, p identity.Principal) (AccountSession, error) {
	return s.ReadAccount(ctx, p)
}

// SelectAccount persists an explicit account choice after checking current
// membership. It never accepts an org id merely because it appeared in a stale
// Principal; membership and account status are read under the user lock.
func (s *Service) SelectAccount(ctx context.Context, p identity.Principal, orgID string) (AccountSession, error) {
	if ids.Validate(p.UserID) != nil || ids.Validate(orgID) != nil {
		return AccountSession{}, fmt.Errorf("identity: select account: user and account required: %w", ErrInvalidInput)
	}
	var result AccountSession
	err := s.transactions.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		user, err := s.repo.LockUserForAccount(ctx, tx, p.UserID)
		if err != nil {
			return err
		}
		if user.IsDisabled() {
			return identity.ErrUserDisabled
		}
		membership, account, err := s.lockAccount(ctx, tx, user.ID, orgID)
		if err != nil {
			return err
		}
		if err := s.repo.SetUserAccount(ctx, tx, user.ID, orgID); err != nil {
			return err
		}
		memberships, err := s.repo.ListMembershipsForUser(ctx, tx, user.ID)
		if err != nil {
			return err
		}
		result = AccountSession{Principal: principalForMemberships(user.ID, user.DisplayName, memberships), Account: account, Membership: membership}
		return nil
	})
	if err != nil {
		return AccountSession{}, err
	}
	return result, nil
}

func (s *Service) lockAccount(ctx context.Context, tx db.Querier, userID, orgID string) (Membership, Organization, error) {
	membership, err := s.repo.LockUserMembership(ctx, tx, userID, orgID)
	if err != nil {
		if errors.Is(err, ErrNotMember) {
			return Membership{}, Organization{}, ErrNotMember
		}
		return Membership{}, Organization{}, err
	}
	account, err := s.repo.LockOrganization(ctx, tx, orgID)
	if err != nil {
		return Membership{}, Organization{}, err
	}
	if !membership.IsActive() {
		return Membership{}, Organization{}, ErrNotMember
	}
	if !selectableAccountStatus(account.Status) {
		return Membership{}, Organization{}, ErrOrgInactive
	}
	return membership, account, nil
}

func (s *Service) createAccount(ctx context.Context, tx db.Querier, user User, actor Actor) (Membership, Organization, error) {
	name := strings.TrimSpace(user.DisplayName)
	if name == "" {
		name = "My account"
	} else {
		name += " account"
	}
	// Names are presentation, never a globally unique login prerequisite.
	slug := "account-" + ids.New()
	org, err := NewOrganization(name, slug, DefaultTimezone)
	if err != nil {
		return Membership{}, Organization{}, err
	}
	org, err = s.repo.CreateOrganization(ctx, tx, org)
	if err != nil {
		return Membership{}, Organization{}, err
	}
	membership, err := s.repo.CreateMembership(ctx, tx, Membership{
		OrgID: org.ID, UserID: user.ID, Role: identity.RoleOwner, Status: MembershipActive,
	})
	if err != nil {
		return Membership{}, Organization{}, err
	}
	org, err = s.repo.UpdateOrganizationStatus(ctx, tx, org.ID, OrgStatusActive)
	if err != nil {
		return Membership{}, Organization{}, err
	}
	if actor.Type == "" {
		actor = Actor{Type: ActorUser, ID: user.ID}
	}
	if _, err := s.repo.AppendAudit(ctx, tx, s.event(ctx, actor, org.ID,
		"organization.created", "organization", org.ID, AuditSucceeded,
		"account provisioned with its first owner", AuditMetadata{
			Slug: org.Slug, Name: org.Name, OwnerUserID: user.ID, AuthSource: "supabase",
		})); err != nil {
		return Membership{}, Organization{}, err
	}
	return membership, org, nil
}

func principalForMemberships(userID, displayName string, memberships []Membership) identity.Principal {
	scopes := make(map[string]identity.Role, len(memberships))
	for _, membership := range memberships {
		if membership.IsActive() {
			scopes[membership.OrgID] = membership.Role
		}
	}
	return identity.NewPrincipal(userID, displayName, scopes)
}

func actorForPrincipal(principal identity.Principal) Actor {
	return Actor{Type: ActorUser, ID: principal.UserID}
}
