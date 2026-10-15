//go:build integration

package identity

import (
	"errors"
	"sync"
	"testing"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

func TestIntegrationEnsureAccountSerializesTabsAndReplaysStalePrincipal(t *testing.T) {
	s := newStack(t)
	user, err := s.repo.CreateUser(s.ctx, s.pool, User{
		Email: unique(t, "account") + "@example.com", DisplayName: "Same Person", AuthSubject: ids.New(),
	})
	if err != nil {
		t.Fatal(err)
	}
	stale := Principal{UserID: user.ID, DisplayName: "old token", Memberships: map[string]Role{"foreign": RoleOwner}}

	const callers = 10
	results := make(chan AccountSession, callers)
	errs := make(chan error, callers)
	var wg sync.WaitGroup
	for i := 0; i < callers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			account, err := s.svc.EnsureAccount(s.ctx, stale)
			if err != nil {
				errs <- err
				return
			}
			results <- account
		}()
	}
	wg.Wait()
	close(results)
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent EnsureAccount: %v", err)
	}
	var first AccountSession
	created := 0
	for got := range results {
		if got.Created {
			created++
		}
		if first.Account.ID == "" {
			first = got
			continue
		}
		if got.Account.ID != first.Account.ID || got.Membership.ID != first.Membership.ID {
			t.Fatalf("concurrent account selection diverged: first=%+v got=%+v", first, got)
		}
	}
	if created != 1 {
		t.Fatalf("created count = %d, want exactly one", created)
	}
	if first.Account.Name != "Same Person account" || !first.Principal.IsMemberOf(first.Account.ID) || first.Principal.IsMemberOf("foreign") {
		t.Fatalf("returned account or refreshed principal = %+v", first)
	}

	replay, err := s.svc.EnsureAccount(s.ctx, stale)
	if err != nil {
		t.Fatalf("EnsureAccount replay: %v", err)
	}
	if replay.Created || replay.Account.ID != first.Account.ID {
		t.Fatalf("replay = %+v, want existing account %s with Created=false", replay, first.Account.ID)
	}
	var mappings int
	if err := s.pool.QueryRow(s.ctx, `SELECT count(*) FROM user_accounts WHERE user_id=$1::uuid`, user.ID).Scan(&mappings); err != nil || mappings != 1 {
		t.Fatalf("mapping count = %d (%v), want one", mappings, err)
	}
}

func TestIntegrationSameDisplayNamesCreateIndependentAccounts(t *testing.T) {
	s := newStack(t)
	makeUser := func() User {
		t.Helper()
		user, err := s.repo.CreateUser(s.ctx, s.pool, User{
			Email: unique(t, "same-name") + "@example.com", DisplayName: "Same Name", AuthSubject: ids.New(),
		})
		if err != nil {
			t.Fatal(err)
		}
		return user
	}
	first, second := makeUser(), makeUser()
	a, err := s.svc.EnsureAccount(s.ctx, Principal{UserID: first.ID})
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.svc.EnsureAccount(s.ctx, Principal{UserID: second.ID})
	if err != nil {
		t.Fatal(err)
	}
	if a.Account.Name != b.Account.Name {
		t.Fatalf("same display names should not block account names: %q != %q", a.Account.Name, b.Account.Name)
	}
	if a.Account.Slug == b.Account.Slug || a.Account.ID == b.Account.ID {
		t.Fatalf("independent accounts collided: first=%+v second=%+v", a.Account, b.Account)
	}
}

func TestIntegrationEnsureAccountChoosesStableMembershipAndExplicitSwitch(t *testing.T) {
	s := newStack(t)
	personEmail := unique(t, "member") + "@example.com"
	person, err := s.repo.CreateUser(s.ctx, s.pool, User{Email: personEmail, DisplayName: "Member", AuthSubject: ids.New()})
	if err != nil {
		t.Fatal(err)
	}
	older := s.createOrg(t, unique(t, "older-owner")+"@example.com")
	newer := s.createOrg(t, unique(t, "newer-owner")+"@example.com")
	if _, err := s.repo.CreateMembership(s.ctx, s.pool, Membership{OrgID: older.Organization.ID, UserID: person.ID, Role: RoleAgent, Status: MembershipActive}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.repo.CreateMembership(s.ctx, s.pool, Membership{OrgID: newer.Organization.ID, UserID: person.ID, Role: RoleOwner, Status: MembershipActive}); err != nil {
		t.Fatal(err)
	}
	stale := Principal{UserID: person.ID}
	chosen, err := s.svc.EnsureAccount(s.ctx, stale)
	if err != nil {
		t.Fatal(err)
	}
	if chosen.Account.ID != newer.Organization.ID || chosen.Membership.Role != RoleOwner {
		t.Fatalf("canonical selection = account %s role %s, want owner account %s", chosen.Account.ID, chosen.Membership.Role, newer.Organization.ID)
	}
	current, err := s.svc.CurrentAccount(s.ctx, stale)
	if err != nil || current.Account.ID != chosen.Account.ID {
		t.Fatalf("CurrentAccount = %+v (%v)", current, err)
	}

	switched, err := s.svc.SelectAccount(s.ctx, stale, older.Organization.ID)
	if err != nil {
		t.Fatalf("SelectAccount: %v", err)
	}
	if switched.Account.ID != older.Organization.ID || switched.Membership.Role != RoleAgent {
		t.Fatalf("selected account = %+v, want explicit agent account %s", switched, older.Organization.ID)
	}
	current, err = s.svc.CurrentAccount(s.ctx, stale)
	if err != nil || current.Account.ID != older.Organization.ID {
		t.Fatalf("CurrentAccount after switch = %+v (%v)", current, err)
	}
	if _, err := s.svc.SelectAccount(s.ctx, stale, ids.New()); !errors.Is(err, ErrNotMember) {
		t.Fatalf("foreign account selection error = %v, want ErrNotMember", err)
	}
	current, err = s.svc.CurrentAccount(s.ctx, stale)
	if err != nil || current.Account.ID != older.Organization.ID {
		t.Fatalf("invalid selection changed mapping: %+v (%v)", current, err)
	}
}

func TestIntegrationMappedUnavailableAccountFailsWithoutFallback(t *testing.T) {
	s := newStack(t)
	email := unique(t, "mapped-owner") + "@example.com"
	target := s.createOrg(t, email)
	user, err := s.repo.GetUserByEmail(s.ctx, s.pool, email)
	if err != nil {
		t.Fatal(err)
	}
	principal, err := s.svc.Principal(s.ctx, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	initial, err := s.svc.EnsureAccount(s.ctx, Principal{UserID: user.ID})
	if err != nil || initial.Account.ID != target.Organization.ID {
		t.Fatalf("EnsureAccount existing membership = %+v (%v)", initial, err)
	}
	otherOwner, err := s.repo.CreateUser(s.ctx, s.pool, User{Email: unique(t, "second-owner") + "@example.com", DisplayName: "Second", AuthSubject: ids.New()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.repo.CreateMembership(s.ctx, s.pool, Membership{OrgID: target.Organization.ID, UserID: otherOwner.ID, Role: RoleOwner, Status: MembershipActive}); err != nil {
		t.Fatal(err)
	}
	otherPrincipal, err := s.svc.Principal(s.ctx, otherOwner.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.svc.RevokeMembership(s.ctx, otherPrincipal, target.Organization.ID, user.ID); err != nil {
		t.Fatalf("revoke mapped membership: %v", err)
	}
	if _, err := s.svc.EnsureAccount(s.ctx, principal); !errors.Is(err, ErrNotMember) {
		t.Fatalf("EnsureAccount after revocation = %v, want ErrNotMember", err)
	}
	if _, err := s.svc.CurrentAccount(s.ctx, principal); !errors.Is(err, ErrNotMember) {
		t.Fatalf("CurrentAccount after revocation = %v, want ErrNotMember", err)
	}
	var mappings int
	if err := s.pool.QueryRow(s.ctx, `SELECT count(*) FROM user_accounts WHERE user_id=$1::uuid AND org_id=$2::uuid`, user.ID, target.Organization.ID).Scan(&mappings); err != nil || mappings != 1 {
		t.Fatalf("mapped account count = %d (%v), want the original mapping retained", mappings, err)
	}
	if _, err := s.svc.SelectAccount(s.ctx, principal, target.Organization.ID); !errors.Is(err, ErrNotMember) {
		t.Fatalf("SelectAccount revoked membership = %v, want ErrNotMember", err)
	}
}

func TestIntegrationSuspendedMappedAccountFailsWithoutFallback(t *testing.T) {
	s := newStack(t)
	user, err := s.repo.CreateUser(s.ctx, s.pool, User{
		Email: unique(t, "suspended") + "@example.com", DisplayName: "Suspended", AuthSubject: ids.New(),
	})
	if err != nil {
		t.Fatal(err)
	}
	initial, err := s.svc.EnsureAccount(s.ctx, Principal{UserID: user.ID})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.svc.SetOrganizationStatus(s.ctx, initial.Principal, initial.Account.ID, OrgStatusSuspended); err != nil {
		t.Fatalf("suspend mapped account: %v", err)
	}
	if _, err := s.svc.EnsureAccount(s.ctx, Principal{UserID: user.ID}); !errors.Is(err, ErrOrgInactive) {
		t.Fatalf("EnsureAccount on suspended mapping = %v, want ErrOrgInactive", err)
	}
	if _, err := s.svc.CurrentAccount(s.ctx, Principal{UserID: user.ID}); !errors.Is(err, ErrOrgInactive) {
		t.Fatalf("CurrentAccount on suspended mapping = %v, want ErrOrgInactive", err)
	}
	var orgID string
	if err := s.pool.QueryRow(s.ctx, `SELECT org_id::text FROM user_accounts WHERE user_id=$1::uuid`, user.ID).Scan(&orgID); err != nil || orgID != initial.Account.ID {
		t.Fatalf("suspended mapping = %q (%v), want retained account %s", orgID, err, initial.Account.ID)
	}
}

func TestIntegrationLegacyCreateOrganizationForUserIsIdempotent(t *testing.T) {
	s := newStack(t)
	user, err := s.repo.CreateUser(s.ctx, s.pool, User{
		Email: unique(t, "legacy-account") + "@example.com", DisplayName: "Legacy", AuthSubject: ids.New(),
	})
	if err != nil {
		t.Fatal(err)
	}
	actor := Actor{Type: ActorUser, ID: user.ID}
	first, err := s.svc.CreateOrganizationForUser(s.ctx, actor, user.ID, "Initial account", unique(t, "legacy-slug"))
	if err != nil {
		t.Fatal(err)
	}
	replay, err := s.svc.CreateOrganizationForUser(s.ctx, actor, user.ID, "Different account", unique(t, "different-slug"))
	if err != nil {
		t.Fatal(err)
	}
	if replay.Organization.ID != first.Organization.ID || replay.Organization.Name != first.Organization.Name {
		t.Fatalf("legacy retry created or changed account: first=%+v replay=%+v", first.Organization, replay.Organization)
	}
	var mappingCount int
	if err := s.pool.QueryRow(s.ctx, `SELECT count(*) FROM user_accounts WHERE user_id=$1::uuid`, user.ID).Scan(&mappingCount); err != nil || mappingCount != 1 {
		t.Fatalf("legacy mapping count = %d (%v), want one", mappingCount, err)
	}
}
