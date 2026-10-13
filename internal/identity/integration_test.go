//go:build integration

package identity

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/clock"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/config"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/dbtest"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/observability"
)

// Why these tests commit instead of rolling back:
//
// audit_events cannot be deleted (a trigger rejects DELETE, including the cascade
// from organizations), so a test that writes an audit row cannot clean up after
// itself by deleting the tenant. Every row these tests create therefore carries a
// random suffix and is addressed by id, which makes cross-test interference
// impossible without needing a delete path the schema deliberately forbids.

const testPassword = "integration-passw0rd"

type stack struct {
	f    *dbtest.Fixture
	repo *Repository
	svc  *Service
	pool db.Querier
	ctx  context.Context
}

func newStack(t *testing.T) *stack {
	t.Helper()
	f := dbtest.New(t)
	repo := NewRepository(f.DB)
	svc, err := NewService(repo, f.Pool, f.DB, clock.Real{}, nil, DefaultSessionPolicy())
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	return &stack{f: f, repo: repo, svc: svc, pool: f.Pool, ctx: ctx}
}

// unique returns a suffix no other test run will produce, for the slug and email
// columns the schema enforces as unique.
func unique(t *testing.T, prefix string) string {
	t.Helper()
	token, err := ids.RandomToken(8)
	if err != nil {
		t.Fatalf("RandomToken: %v", err)
	}
	return prefix + "-" + token
}

func (s *stack) createOrg(t *testing.T, email string) OrganizationAggregate {
	t.Helper()
	slug := unique(t, "org")
	agg, err := s.svc.CreateOrganization(s.ctx, Actor{Type: ActorSystem, ID: "integration-test"}, NewOrganizationInput{
		Name:             "Integration " + slug,
		Slug:             slug,
		Timezone:         "Asia/Kolkata",
		OwnerEmail:       email,
		OwnerDisplayName: "Owner One",
		OwnerPassword:    testPassword,
	})
	if err != nil {
		t.Fatalf("CreateOrganization: %v", err)
	}
	return agg
}

// principalFor authenticates a user and returns their principal, failing the test
// on any step so the assertions below stay about behavior and not plumbing.
func (s *stack) principalFor(t *testing.T, email string) Principal {
	t.Helper()
	result, err := s.svc.Login(s.ctx, LoginInput{Email: email, Password: testPassword, IP: "127.0.0.1", UserAgent: "go-test"})
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	principal, err := s.svc.Authenticate(s.ctx, result.Token)
	if err != nil {
		t.Fatalf("Authenticate: %v", err)
	}
	return principal
}

func (s *stack) auditActions(t *testing.T, orgID string) []string {
	t.Helper()
	events, err := s.repo.ListAudit(s.ctx, s.pool, orgID, AuditFilter{})
	if err != nil {
		t.Fatalf("ListAudit: %v", err)
	}
	out := make([]string, 0, len(events))
	for _, e := range events {
		if e.OrgID != orgID {
			t.Fatalf("ListAudit returned org %s while scoped to %s: the query is not scoped", e.OrgID, orgID)
		}
		out = append(out, e.Action)
	}
	return out
}

// TestIntegrationCreateOrganizationWithOwner is the aggregate write: three tables
// and one audit row, in one transaction, returning the whole shape.
func TestIntegrationCreateOrganizationWithOwner(t *testing.T) {
	s := newStack(t)
	email := unique(t, "owner") + "@example.com"
	agg := s.createOrg(t, email)

	if agg.Organization.ID == "" || agg.Owner.ID == "" || agg.Membership.ID == "" {
		t.Fatalf("aggregate missing identifiers: %+v", agg)
	}
	if agg.Organization.Status != OrgStatusDraft {
		t.Errorf("status = %s, want draft: a new tenant must not be able to act", agg.Organization.Status)
	}
	if agg.Organization.Timezone != "Asia/Kolkata" {
		t.Errorf("timezone = %q", agg.Organization.Timezone)
	}
	if agg.Membership.Role != RoleOwner || agg.Membership.Status != MembershipActive {
		t.Errorf("membership = %s/%s, want owner/active", agg.Membership.Role, agg.Membership.Status)
	}
	// The aggregate must not hand a caller a hash it could not have needed.
	if agg.Owner.PasswordHash != "" {
		t.Error("returned user carries a password hash")
	}

	// Read every table back through the repository to prove the rows landed.
	org, err := s.repo.GetOrganization(s.ctx, s.pool, agg.Organization.ID)
	if err != nil {
		t.Fatalf("GetOrganization: %v", err)
	}
	if org.Slug != agg.Organization.Slug {
		t.Errorf("slug = %q, want %q", org.Slug, agg.Organization.Slug)
	}
	bySlug, err := s.repo.GetOrganizationBySlug(s.ctx, s.pool, agg.Organization.Slug)
	if err != nil {
		t.Fatalf("GetOrganizationBySlug: %v", err)
	}
	if bySlug.ID != org.ID {
		t.Errorf("slug lookup resolved %s, want %s", bySlug.ID, org.ID)
	}
	user, err := s.repo.GetUserByEmail(s.ctx, s.pool, strings.ToUpper(email))
	if err != nil {
		t.Fatalf("GetUserByEmail with different case: %v", err)
	}
	if user.ID != agg.Owner.ID {
		t.Errorf("email lookup resolved %s, want %s", user.ID, agg.Owner.ID)
	}
	if user.PasswordHash == "" {
		t.Error("stored hash is empty: login would be impossible")
	}
	if !strings.HasPrefix(user.PasswordHash, "argon2id$v=19$m=65536,t=3,p=4$") {
		t.Errorf("stored hash is not the documented encoding: %q", user.PasswordHash)
	}

	memberships, err := s.repo.ListMemberships(s.ctx, s.pool, org.ID)
	if err != nil {
		t.Fatalf("ListMemberships: %v", err)
	}
	if len(memberships) != 1 || memberships[0].UserID != user.ID {
		t.Fatalf("memberships = %+v, want exactly the owner", memberships)
	}

	principal, err := s.svc.Principal(s.ctx, user.ID)
	if err != nil {
		t.Fatalf("Principal: %v", err)
	}
	if role, ok := principal.RoleIn(org.ID); !ok || role != RoleOwner {
		t.Fatalf("principal roles = %v, want owner in %s", principal.Memberships, org.ID)
	}
	if !principal.Can(org.ID, ActionOrgManage) {
		t.Error("owner denied org.manage")
	}

	actions := s.auditActions(t, org.ID)
	if !slices.Contains(actions, "organization.created") {
		t.Fatalf("audit actions = %v, want organization.created", actions)
	}
}

func TestIntegrationDuplicateEmailRejected(t *testing.T) {
	s := newStack(t)
	email := unique(t, "dup") + "@example.com"
	first := s.createOrg(t, email)

	// The same address must not open a second identity, even in a different
	// tenant: one person is one user row.
	secondSlug := unique(t, "org")
	_, err := s.svc.CreateOrganization(s.ctx, Actor{Type: ActorSystem, ID: "integration-test"}, NewOrganizationInput{
		Name:          "Duplicate " + secondSlug,
		Slug:          secondSlug,
		OwnerEmail:    email,
		OwnerPassword: testPassword,
	})
	if !errors.Is(err, ErrDuplicateEmail) {
		t.Fatalf("err = %v, want ErrDuplicateEmail", err)
	}

	// Atomicity: the tenant that failed to gain an owner must not exist either.
	var count int
	if err := s.f.Pool.QueryRow(s.ctx, `SELECT count(*) FROM organizations WHERE slug = $1`, secondSlug).Scan(&count); err != nil {
		t.Fatalf("count organizations: %v", err)
	}
	if count != 0 {
		t.Fatalf("failed aggregate left %d organization row(s): the transaction did not roll back", count)
	}
	// And the first tenant is untouched.
	if _, err := s.repo.GetOrganization(s.ctx, s.pool, first.Organization.ID); err != nil {
		t.Fatalf("first organization: %v", err)
	}

	// A duplicate membership pair is the same story one table down.
	other := s.createOrg(t, unique(t, "other")+"@example.com")
	if _, err := s.repo.CreateMembership(s.ctx, s.pool, Membership{
		OrgID:  other.Organization.ID,
		UserID: other.Owner.ID,
		Role:   RoleAdmin,
		Status: MembershipActive,
	}); !errors.Is(err, ErrAlreadyMember) {
		t.Fatalf("duplicate membership err = %v, want ErrAlreadyMember", err)
	}
	// A duplicate slug is refused without touching the email path.
	if _, err := s.svc.CreateOrganization(s.ctx, Actor{Type: ActorSystem, ID: "x"}, NewOrganizationInput{
		Name:             "Slug Clash",
		Slug:             first.Organization.Slug,
		OwnerEmail:       unique(t, "fresh") + "@example.com",
		OwnerAuthSubject: unique(t, "subj"),
	}); !errors.Is(err, ErrDuplicateSlug) {
		t.Fatalf("duplicate slug err = %v, want ErrDuplicateSlug", err)
	}
}

// TestIntegrationSessionLifecycle exercises the app-mode auth path end to end:
// login, authenticate, revoke, and the failures that must follow.
func TestIntegrationSessionLifecycle(t *testing.T) {
	s := newStack(t)
	email := unique(t, "session") + "@example.com"
	agg := s.createOrg(t, email)

	result, err := s.svc.Login(s.ctx, LoginInput{Email: email, Password: testPassword, IP: "127.0.0.1", UserAgent: "go-test/1.0"})
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	if len(result.Token) != SessionTokenBytes*2 {
		t.Fatalf("token length %d, want %d", len(result.Token), SessionTokenBytes*2)
	}
	if result.Session.TokenHash == result.Token {
		t.Fatal("session stored the bearer token")
	}
	if result.Session.TokenHint != result.Token[:TokenHintLen] {
		t.Fatalf("hint %q, want %q", result.Session.TokenHint, result.Token[:TokenHintLen])
	}
	if result.User.PasswordHash != "" {
		t.Error("login result carries a password hash")
	}
	var lastLogin *time.Time
	if err := s.f.Pool.QueryRow(s.ctx, `SELECT last_login_at FROM users WHERE id = $1::uuid`, agg.Owner.ID).Scan(&lastLogin); err != nil {
		t.Fatalf("last_login_at: %v", err)
	}
	if lastLogin == nil {
		t.Fatal("login did not record last_login_at")
	}

	principal, err := s.svc.Authenticate(s.ctx, result.Token)
	if err != nil {
		t.Fatalf("Authenticate: %v", err)
	}
	if principal.UserID != agg.Owner.ID || principal.SessionID != result.Session.ID {
		t.Fatalf("principal = %+v, want user %s session %s", principal, agg.Owner.ID, result.Session.ID)
	}
	if !principal.IsAdminIn(agg.Organization.ID) {
		t.Fatal("owner not admin in their own tenant")
	}

	// The touch is write-bounded. This session was minted by the login above, so it
	// is younger than the touch interval and authenticating must not issue an UPDATE.
	var justAfterLogin *time.Time
	if err := s.f.Pool.QueryRow(s.ctx, `SELECT last_used_at FROM auth_sessions WHERE id = $1::uuid`, result.Session.ID).Scan(&justAfterLogin); err != nil {
		t.Fatalf("last_used_at: %v", err)
	}
	if justAfterLogin != nil {
		t.Fatalf("authenticate touched inside the touch interval: %v", *justAfterLogin)
	}

	// Age the session past the interval and the next read becomes worth a write.
	// Backdating created_at is what makes this deterministic instead of a sleep.
	if _, err := s.f.Pool.Exec(s.ctx,
		`UPDATE auth_sessions SET created_at = now() - interval '2 minutes' WHERE id = $1::uuid`,
		result.Session.ID); err != nil {
		t.Fatalf("backdate session: %v", err)
	}
	if _, err := s.svc.Authenticate(s.ctx, result.Token); err != nil {
		t.Fatalf("Authenticate after the interval: %v", err)
	}
	var afterTouch *time.Time
	if err := s.f.Pool.QueryRow(s.ctx, `SELECT last_used_at FROM auth_sessions WHERE id = $1::uuid`, result.Session.ID).Scan(&afterTouch); err != nil {
		t.Fatalf("last_used_at after touch: %v", err)
	}
	if afterTouch == nil {
		t.Fatal("session older than the touch interval was not touched")
	}

	// A second authenticate inside the interval must hold the same value: a client
	// polling the inbox cannot turn every request into an UPDATE.
	if _, err := s.svc.Authenticate(s.ctx, result.Token); err != nil {
		t.Fatalf("second Authenticate: %v", err)
	}
	var afterSecond *time.Time
	if err := s.f.Pool.QueryRow(s.ctx, `SELECT last_used_at FROM auth_sessions WHERE id = $1::uuid`, result.Session.ID).Scan(&afterSecond); err != nil {
		t.Fatalf("last_used_at again: %v", err)
	}
	if afterSecond == nil || !afterSecond.Equal(*afterTouch) {
		t.Fatalf("touch wrote twice within the interval: %v then %v", afterTouch, afterSecond)
	}

	// A second login is a second session: one active session per device is the
	// product requirement, not one per user.
	other, err := s.svc.Login(s.ctx, LoginInput{Email: email, Password: testPassword, IP: "::1"})
	if err != nil {
		t.Fatalf("second Login: %v", err)
	}
	if other.Token == result.Token {
		t.Fatal("two logins produced the same token")
	}

	sessionID, err := s.svc.Logout(s.ctx, result.Token)
	if err != nil {
		t.Fatalf("Logout: %v", err)
	}
	if sessionID != result.Session.ID {
		t.Fatalf("logout returned session %s, want %s", sessionID, result.Session.ID)
	}
	if _, err := s.svc.Authenticate(s.ctx, result.Token); !errors.Is(err, ErrSessionExpired) {
		t.Fatalf("revoked token authenticated: %v", err)
	}
	// The other session is unaffected: revocation is per session, not per user.
	if _, err := s.svc.Authenticate(s.ctx, other.Token); err != nil {
		t.Fatalf("unrelated session was revoked too: %v", err)
	}
	if _, err := s.svc.Logout(s.ctx, result.Token); !errors.Is(err, ErrSessionExpired) {
		t.Fatalf("second logout err = %v, want ErrSessionExpired", err)
	}

	// An unknown token and an expired one are the same answer.
	if _, err := s.svc.Authenticate(s.ctx, "deadbeefdeadbeefdeadbeefdeadbeef"); !errors.Is(err, ErrSessionExpired) {
		t.Fatalf("unknown token err = %v, want ErrSessionExpired", err)
	}
	if _, err := s.svc.Authenticate(s.ctx, "  "); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("empty token err = %v, want ErrInvalidToken", err)
	}
	// Expiry against a real row: the session is created through the repository, then
	// aged three hours. created_at moves with expires_at because the schema refuses a
	// session that expires before it was created, and this suite does not sleep to
	// let a short ttl lapse.
	expired, err := MintSession(agg.Owner.ID, s.svc.clk.Now(),
		SessionPolicy{TTL: time.Minute, TouchInterval: time.Minute}, "", "")
	if err != nil {
		t.Fatalf("MintSession: %v", err)
	}
	stored, err := s.repo.CreateSession(s.ctx, s.pool, expired.Session)
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	s.f.Exec(t, s.ctx, `UPDATE auth_sessions
		SET created_at = now() - interval '3 hours',
		    expires_at = now() - interval '2 hours'
		WHERE id = $1::uuid`, stored.ID)
	if _, err := s.svc.Authenticate(s.ctx, expired.Token); !errors.Is(err, ErrSessionExpired) {
		t.Fatalf("expired session err = %v, want ErrSessionExpired", err)
	}

	// Credential failures are indistinguishable from each other.
	if _, err := s.svc.Login(s.ctx, LoginInput{Email: email, Password: testPassword + "wrong"}); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("wrong password err = %v, want ErrInvalidCredentials", err)
	}
	if _, err := s.svc.Login(s.ctx, LoginInput{Email: unique(t, "nobody") + "@example.com", Password: testPassword}); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("unknown address err = %v, want ErrInvalidCredentials", err)
	}
	// A disabled identity cannot authenticate even with a live session.
	s.f.Exec(t, s.ctx, `UPDATE users SET status = 'disabled' WHERE id = $1::uuid`, agg.Owner.ID)
	if _, err := s.svc.Login(s.ctx, LoginInput{Email: email, Password: testPassword}); !errors.Is(err, ErrUserDisabled) {
		t.Fatalf("disabled login err = %v, want ErrUserDisabled", err)
	}
	if _, err := s.svc.Authenticate(s.ctx, other.Token); !errors.Is(err, ErrUserDisabled) {
		t.Fatalf("disabled session authenticate err = %v, want ErrUserDisabled", err)
	}
}

// TestIntegrationCrossTenantIsolation is the guard the whole design rests on: the
// same repository method, called with a different org id, sees nothing.
func TestIntegrationCrossTenantIsolation(t *testing.T) {
	s := newStack(t)
	alphaEmail := unique(t, "alpha") + "@example.com"
	betaEmail := unique(t, "beta") + "@example.com"
	alpha := s.createOrg(t, alphaEmail)
	beta := s.createOrg(t, betaEmail)

	// Reads.
	alphaMembers, err := s.repo.ListMemberships(s.ctx, s.pool, alpha.Organization.ID)
	if err != nil {
		t.Fatalf("ListMemberships alpha: %v", err)
	}
	betaMembers, err := s.repo.ListMemberships(s.ctx, s.pool, beta.Organization.ID)
	if err != nil {
		t.Fatalf("ListMemberships beta: %v", err)
	}
	if len(alphaMembers) != 1 || len(betaMembers) != 1 {
		t.Fatalf("membership counts = %d/%d, want 1/1", len(alphaMembers), len(betaMembers))
	}
	if alphaMembers[0].UserID == betaMembers[0].UserID {
		t.Fatal("both tenants resolved to the same user")
	}
	// The cross-tenant read a Principal is built from: each user sees one org.
	alphaPrincipal, err := s.svc.Principal(s.ctx, alpha.Owner.ID)
	if err != nil {
		t.Fatalf("Principal alpha: %v", err)
	}
	if !slices.Equal(alphaPrincipal.OrgIDs(), []string{alpha.Organization.ID}) {
		t.Fatalf("alpha principal orgs = %v, want only %s", alphaPrincipal.OrgIDs(), alpha.Organization.ID)
	}

	// A scoped lookup for a foreign pair finds nothing, and says so with
	// ErrNotMember rather than revealing that the user exists elsewhere.
	if _, err := s.repo.GetMembership(s.ctx, s.pool, beta.Organization.ID, alpha.Owner.ID); !errors.Is(err, ErrNotMember) {
		t.Fatalf("cross-tenant GetMembership err = %v, want ErrNotMember", err)
	}
	// Scoped writes cannot reach across either: the WHERE clause carries org_id, so
	// alpha's owner row is untouched by a call naming beta.
	if _, err := s.repo.UpdateMembershipRole(s.ctx, s.pool, beta.Organization.ID, alpha.Owner.ID, RoleAgent); !errors.Is(err, ErrNotMember) {
		t.Fatalf("cross-tenant UpdateMembershipRole err = %v, want ErrNotMember", err)
	}
	if _, err := s.repo.UpdateMembershipStatus(s.ctx, s.pool, beta.Organization.ID, alpha.Owner.ID, MembershipRevoked); !errors.Is(err, ErrNotMember) {
		t.Fatalf("cross-tenant UpdateMembershipStatus err = %v, want ErrNotMember", err)
	}
	still, err := s.repo.GetMembership(s.ctx, s.pool, alpha.Organization.ID, alpha.Owner.ID)
	if err != nil {
		t.Fatalf("GetMembership alpha: %v", err)
	}
	if still.Role != RoleOwner || still.Status != MembershipActive {
		t.Fatalf("alpha membership = %s/%s, want owner/active: a foreign write changed it", still.Role, still.Status)
	}
	// Locking owners for a foreign tenant yields an empty set, so a guard built on
	// it refuses rather than counting the other tenant's owners.
	locked, err := s.repo.LockOwnerMemberships(s.ctx, s.pool, beta.Organization.ID)
	if err != nil {
		t.Fatalf("LockOwnerMemberships beta: %v", err)
	}
	if len(locked) != 1 || locked[0].UserID != beta.Owner.ID {
		t.Fatalf("locked owners = %+v, want only beta's owner", locked)
	}

	// The service layer refuses on the same grounds, before any query runs.
	if _, err := s.svc.InviteMember(s.ctx, alphaPrincipal, beta.Organization.ID, betaEmail, RoleAdmin); !errors.Is(err, ErrNotMember) {
		t.Fatalf("cross-tenant InviteMember err = %v, want ErrNotMember", err)
	}
	if err := s.svc.Authorize(s.ctx, alphaPrincipal, beta.Organization.ID, ActionInboxRead); !errors.Is(err, ErrNotMember) {
		t.Fatalf("cross-tenant Authorize err = %v, want ErrNotMember", err)
	}

	// Audit reads are scoped too, including a filter that names a foreign target.
	betaActions := s.auditActions(t, beta.Organization.ID)
	if !slices.Contains(betaActions, "organization.created") {
		t.Fatalf("beta audit actions = %v", betaActions)
	}
	foreign, err := s.repo.ListAudit(s.ctx, s.pool, beta.Organization.ID, AuditFilter{TargetID: alpha.Organization.ID})
	if err != nil {
		t.Fatalf("ListAudit with foreign target: %v", err)
	}
	if len(foreign) != 0 {
		t.Fatalf("audit rows leaked across tenants: %+v", foreign)
	}
	byAction, err := s.repo.ListAudit(s.ctx, s.pool, alpha.Organization.ID, AuditFilter{Actions: []string{"membership.invited"}})
	if err != nil {
		t.Fatalf("ListAudit filtered: %v", err)
	}
	if len(byAction) != 0 {
		t.Fatalf("unexpected alpha audit rows: %+v", byAction)
	}
}

// TestIntegrationLastOwnerGuard is the invariant expressed in the schema comment
// ("owner: cannot be removed while they are the last owner"), enforced in a
// transaction.
func TestIntegrationLastOwnerGuard(t *testing.T) {
	s := newStack(t)
	ownerEmail := unique(t, "solo") + "@example.com"
	agg := s.createOrg(t, ownerEmail)
	principal := s.principalFor(t, ownerEmail)

	secondEmail := unique(t, "second") + "@example.com"
	s.f.Exec(t, s.ctx, `INSERT INTO users (id, email, display_name, password_hash) VALUES ($1::uuid, $2, 'Second', $3)`,
		ids.New(), secondEmail, mustHash(t, testPassword))
	second, err := s.repo.GetUserByEmail(s.ctx, s.pool, secondEmail)
	if err != nil {
		t.Fatalf("GetUserByEmail: %v", err)
	}

	if _, err := s.svc.ChangeRole(s.ctx, principal, agg.Organization.ID, agg.Owner.ID, RoleAdmin); !errors.Is(err, ErrLastOwner) {
		t.Fatalf("demote last owner err = %v, want ErrLastOwner", err)
	}
	if _, err := s.svc.RevokeMembership(s.ctx, principal, agg.Organization.ID, agg.Owner.ID); !errors.Is(err, ErrLastOwner) {
		t.Fatalf("revoke last owner err = %v, want ErrLastOwner", err)
	}
	// The tenant still has its owner, and the guard did not write anything.
	current, err := s.repo.GetMembership(s.ctx, s.pool, agg.Organization.ID, agg.Owner.ID)
	if err != nil || current.Role != RoleOwner || current.Status != MembershipActive {
		t.Fatalf("membership = %+v (%v), want an untouched owner", current, err)
	}

	// Invite a second owner: now either can be demoted.
	invited, err := s.svc.InviteMember(s.ctx, principal, agg.Organization.ID, secondEmail, RoleOwner)
	if err != nil {
		t.Fatalf("InviteMember: %v", err)
	}
	if invited.Status != MembershipInvited {
		t.Fatalf("invited membership status = %s, want invited", invited.Status)
	}
	// An invited second owner is not a fallback: the guard counts owners who can
	// actually act.
	if _, err := s.svc.ChangeRole(s.ctx, principal, agg.Organization.ID, agg.Owner.ID, RoleAdmin); !errors.Is(err, ErrLastOwner) {
		t.Fatalf("demote owner with only an invited peer err = %v, want ErrLastOwner", err)
	}
	// Accepting the invitation is what promotes the second owner. A principal built
	// before acceptance has no scope at all, which is the point: an invited
	// membership grants nothing.
	secondPrincipal, err := s.svc.Principal(s.ctx, second.ID)
	if err != nil {
		t.Fatalf("Principal for second user: %v", err)
	}
	if len(secondPrincipal.OrgIDs()) != 0 {
		t.Fatalf("an invited membership granted scope: %v", secondPrincipal.OrgIDs())
	}
	if _, err := s.svc.AcceptInvitation(s.ctx, secondPrincipal, agg.Organization.ID); err != nil {
		t.Fatalf("AcceptInvitation: %v", err)
	}
	secondPrincipal = s.mustPrincipalFor(t, second.ID)
	if !secondPrincipal.Can(agg.Organization.ID, ActionOrgManage) {
		t.Fatal("accepted owner lacks org.manage")
	}

	if _, err := s.svc.ChangeRole(s.ctx, principal, agg.Organization.ID, agg.Owner.ID, RoleAdmin); err != nil {
		t.Fatalf("demote one of two owners: %v", err)
	}
	demoted, err := s.repo.GetMembership(s.ctx, s.pool, agg.Organization.ID, agg.Owner.ID)
	if err != nil || demoted.Role != RoleAdmin {
		t.Fatalf("membership = %+v (%v), want admin", demoted, err)
	}
	// The remaining owner can still revoke the demoted one.
	if _, err := s.svc.RevokeMembership(s.ctx, secondPrincipal, agg.Organization.ID, agg.Owner.ID); err != nil {
		t.Fatalf("revoke a non-last owner: %v", err)
	}
	revoked, err := s.repo.GetMembership(s.ctx, s.pool, agg.Organization.ID, agg.Owner.ID)
	if err != nil || revoked.Status != MembershipRevoked {
		t.Fatalf("membership = %+v (%v), want revoked", revoked, err)
	}
	// Restoring that member to owner is allowed: adding an owner can never strand a
	// tenant, and the row stays revoked so the grant is still not access.
	restored, err := s.svc.ChangeRole(s.ctx, secondPrincipal, agg.Organization.ID, agg.Owner.ID, RoleOwner)
	if err != nil {
		t.Fatalf("restore a revoked member as owner: %v", err)
	}
	if restored.Role != RoleOwner || restored.Status != MembershipRevoked {
		t.Fatalf("restored membership = %s/%s, want owner/revoked", restored.Role, restored.Status)
	}
	// With two owner rows but one active owner, the active one is still protected:
	// a revoked row is not a fallback human.
	if _, err := s.svc.ChangeRole(s.ctx, secondPrincipal, agg.Organization.ID, second.ID, RoleAdmin); !errors.Is(err, ErrLastOwner) {
		t.Fatalf("demote the last active owner beside a revoked owner err = %v, want ErrLastOwner", err)
	}
	// Reactivating the restored owner is what unblocks the demotion.
	s.f.Exec(t, s.ctx, `UPDATE organization_memberships SET status = 'active' WHERE org_id = $1::uuid AND user_id = $2::uuid`,
		agg.Organization.ID, agg.Owner.ID)
	if _, err := s.svc.ChangeRole(s.ctx, secondPrincipal, agg.Organization.ID, second.ID, RoleAdmin); err != nil {
		t.Fatalf("demote one of two active owners: %v", err)
	}

	actions := s.auditActions(t, agg.Organization.ID)
	for _, want := range []string{"organization.created", "membership.invited", "membership.accepted", "membership.role_changed", "membership.revoked"} {
		if !slices.Contains(actions, want) {
			t.Fatalf("audit actions = %v, want %s", actions, want)
		}
	}
}

// mustPrincipalFor returns a user's principal as it is right now in the database.
func (s *stack) mustPrincipalFor(t *testing.T, userID string) Principal {
	t.Helper()
	principal, err := s.svc.Principal(s.ctx, userID)
	if err != nil {
		t.Fatalf("Principal: %v", err)
	}
	return principal
}

// TestIntegrationConcurrentDemotionOfTwoOwners is deterministic in two ways: a
// channel gate holds both goroutines until both are ready, and the row lock taken
// inside the transaction serializes the two attempts. Exactly one demotion can
// succeed, and the assertion does not depend on which one wins.
func TestIntegrationConcurrentDemotionOfTwoOwners(t *testing.T) {
	s := newStack(t)
	ownerAEmail := unique(t, "owner-a") + "@example.com"
	agg := s.createOrg(t, ownerAEmail)
	orgID := agg.Organization.ID

	ownerB := unique(t, "owner-b") + "@example.com"
	s.f.Exec(t, s.ctx, `INSERT INTO users (id, email, display_name, password_hash) VALUES ($1::uuid, $2, 'Owner B', $3)`,
		ids.New(), ownerB, mustHash(t, testPassword))
	userB, err := s.repo.GetUserByEmail(s.ctx, s.pool, ownerB)
	if err != nil {
		t.Fatalf("GetUserByEmail: %v", err)
	}
	if _, err := s.repo.CreateMembership(s.ctx, s.pool, Membership{
		OrgID: orgID, UserID: userB.ID, Role: RoleOwner, Status: MembershipActive,
	}); err != nil {
		t.Fatalf("second owner: %v", err)
	}
	owners, err := s.repo.ListMemberships(s.ctx, s.pool, orgID)
	if err != nil || len(owners) != 2 {
		t.Fatalf("owners = %+v (%v), want two", owners, err)
	}
	principal := NewPrincipal(agg.Owner.ID, "", "Owner A", owners)

	var (
		gate    = make(chan struct{})
		ready   sync.WaitGroup
		ran     sync.WaitGroup
		results = make([]error, 2)
		targets = []string{agg.Owner.ID, userB.ID}
	)
	for i := range targets {
		ready.Add(1)
		ran.Add(1)
		go func(i int) {
			defer ran.Done()
			ready.Done()
			<-gate // both goroutines are parked here until the test releases them
			_, results[i] = s.svc.ChangeRole(s.ctx, principal, orgID, targets[i], RoleAdmin)
		}(i)
	}
	ready.Wait()
	close(gate)
	ran.Wait()

	succeeded, blocked := 0, 0
	for i, err := range results {
		switch {
		case err == nil:
			succeeded++
		case errors.Is(err, ErrLastOwner):
			blocked++
		default:
			t.Fatalf("attempt %d returned an unexpected error: %v", i, err)
		}
	}
	if succeeded != 1 || blocked != 1 {
		t.Fatalf("results = %v: want exactly one demotion to succeed and one to be refused as the last owner", results)
	}

	// The invariant the guard exists for, read back from the database.
	remaining, err := s.repo.LockOwnerMemberships(s.ctx, s.pool, orgID)
	if err != nil {
		t.Fatalf("LockOwnerMemberships: %v", err)
	}
	if len(remaining) != 1 || !remaining[0].IsActive() {
		t.Fatalf("remaining owners = %+v, want exactly one active owner", remaining)
	}
	var roleOfA string
	if err := s.f.Pool.QueryRow(s.ctx, `SELECT role FROM organization_memberships WHERE org_id = $1::uuid AND user_id = $2::uuid`,
		orgID, agg.Owner.ID).Scan(&roleOfA); err != nil {
		t.Fatalf("read role: %v", err)
	}
	if roleOfA != RoleOwner.String() && roleOfA != RoleAdmin.String() {
		t.Fatalf("role of owner A = %q, want one of the two outcomes", roleOfA)
	}

	// Only the accepted change was audited: a refused one is not evidence of a
	// change that did not happen.
	roleChanges, err := s.repo.ListAudit(s.ctx, s.pool, orgID, AuditFilter{Actions: []string{"membership.role_changed"}})
	if err != nil {
		t.Fatalf("ListAudit: %v", err)
	}
	if len(roleChanges) != 1 {
		t.Fatalf("role_changed audit rows = %d, want 1: %+v", len(roleChanges), roleChanges)
	}
}

func TestIntegrationAuthorizationAuditsDenials(t *testing.T) {
	s := newStack(t)
	email := unique(t, "agentmail") + "@example.com"
	agg := s.createOrg(t, email)

	// Give the owner a plain agent to authorize against.
	agentEmail := unique(t, "agent") + "@example.com"
	s.f.Exec(t, s.ctx, `INSERT INTO users (id, email, display_name, password_hash) VALUES ($1::uuid, $2, 'Agent', $3)`,
		ids.New(), agentEmail, mustHash(t, testPassword))
	agent, err := s.repo.GetUserByEmail(s.ctx, s.pool, agentEmail)
	if err != nil {
		t.Fatalf("GetUserByEmail: %v", err)
	}
	agentMembership, err := s.repo.CreateMembership(s.ctx, s.pool, Membership{
		OrgID: agg.Organization.ID, UserID: agent.ID, Role: RoleAgent, Status: MembershipActive, InvitedBy: agg.Owner.ID,
	})
	if err != nil {
		t.Fatalf("CreateMembership: %v", err)
	}
	agentPrincipal := NewPrincipal(agent.ID, "session-1", "Agent", []Membership{agentMembership})

	requestID := unique(t, "req")
	correlationID := unique(t, "corr")
	ctx := observability.NewContext(s.ctx, observability.RequestContext{
		RequestID:     requestID,
		CorrelationID: correlationID,
		OrgID:         agg.Organization.ID,
		ActorID:       agent.ID,
	})

	// A grant writes no audit row: Authorize runs on every request, including the
	// polling an inbox UI does.
	if err := s.svc.Authorize(ctx, agentPrincipal, agg.Organization.ID, ActionInboxReply); err != nil {
		t.Fatalf("Authorize granted action failed: %v", err)
	}
	// An under-privileged member is refused and recorded.
	if err := s.svc.Authorize(ctx, agentPrincipal, agg.Organization.ID, ActionAssistantManage); !errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("Authorize err = %v, want ErrPermissionDenied", err)
	}
	// A stranger to the tenant is refused with the other sentinel.
	stranger := NewPrincipal(ids.New(), "", "Stranger", nil)
	if err := s.svc.Authorize(ctx, stranger, agg.Organization.ID, ActionInboxRead); !errors.Is(err, ErrNotMember) {
		t.Fatalf("Authorize stranger err = %v, want ErrNotMember", err)
	}

	events, err := s.repo.ListAudit(ctx, s.pool, agg.Organization.ID, AuditFilter{Actions: []string{"authorization.denied"}})
	if err != nil {
		t.Fatalf("ListAudit: %v", err)
	}
	if len(events) != 2 {
		t.Fatalf("denial rows = %d, want 2: %+v", len(events), events)
	}
	byActor := map[string]AuditEvent{}
	denials := 0
	for _, e := range events {
		if e.Outcome != AuditDenied {
			t.Errorf("denial outcome = %s, want denied", e.Outcome)
		}
		if e.RequestID != requestID || e.CorrelationID != correlationID {
			t.Errorf("denial carried request %q correlation %q, want %q and %q: the audit row must be joinable to the log stream",
				e.RequestID, e.CorrelationID, requestID, correlationID)
		}
		if e.TargetID != agg.Organization.ID {
			t.Errorf("denial target = %s, want the organization it was refused in", e.TargetID)
		}
		byActor[e.ActorID] = e
		denials++
	}
	if e := byActor[agent.ID]; e.Reason == "" || !strings.Contains(e.Reason, string(ActionAssistantManage)) {
		t.Errorf("agent denial reason = %q, want it to name the action", e.Reason)
	}
	if e := byActor[stranger.UserID]; !strings.Contains(e.Reason, "no membership") {
		t.Errorf("stranger denial reason = %q", e.Reason)
	}
	// Grants are not recorded: Authorize runs on every request, including the
	// polling an inbox UI does, and a granted read is not an event worth storing.
	all := s.auditActions(t, agg.Organization.ID)
	counted := 0
	for _, a := range all {
		if a == "authorization.denied" {
			counted++
		}
	}
	if counted != 2 {
		t.Fatalf("audit actions = %v, want exactly two denials", all)
	}
}

// TestIntegrationAuditIsAppendOnly proves the schema, not a convention: a write to
// audit_events that is not an insert fails at the trigger.
func TestIntegrationAuditIsAppendOnly(t *testing.T) {
	s := newStack(t)
	email := unique(t, "appendonly") + "@example.com"
	agg := s.createOrg(t, email)

	events, err := s.repo.ListAudit(s.ctx, s.pool, agg.Organization.ID, AuditFilter{})
	if err != nil || len(events) == 0 {
		t.Fatalf("ListAudit = %+v (%v), want the creation event", events, err)
	}
	created := events[0]
	if created.Metadata.Slug != agg.Organization.Slug {
		t.Errorf("metadata = %v, want the slug", created.Metadata)
	}

	for _, statement := range []struct {
		sql  string
		args []any
	}{
		{"UPDATE audit_events SET action = 'tampered' WHERE id = $1::uuid", []any{created.ID}},
		{"UPDATE audit_events SET outcome = 'succeeded' WHERE id = $1::uuid", []any{created.ID}},
		{"DELETE FROM audit_events WHERE id = $1::uuid", []any{created.ID}},
		{"DELETE FROM audit_events WHERE org_id = $1::uuid", []any{agg.Organization.ID}},
	} {
		_, err := s.f.Pool.Exec(s.ctx, statement.sql, statement.args...)
		if err == nil {
			t.Fatalf("%s succeeded: the append-only trigger is not enforced", statement.sql)
		}
		if !strings.Contains(err.Error(), "append-only") {
			t.Fatalf("%s failed for another reason: %v", statement.sql, err)
		}
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
			t.Fatalf("%s error = %v, want SQLSTATE 42501", statement.sql, err)
		}
	}

	// Deleting the tenant is refused for the same reason: the cascade would delete
	// audit rows. This is the retention job's problem, not a repository hole.
	if _, err := s.f.Pool.Exec(s.ctx, `DELETE FROM organizations WHERE id = $1::uuid`, agg.Organization.ID); err == nil {
		t.Fatal("deleting an audited organization succeeded")
	}

	// Appending is still fine, and an invalid payload is refused before SQL.
	confidence := 0.8
	if _, err := s.repo.AppendAudit(s.ctx, s.pool, AuditEvent{
		OrgID: agg.Organization.ID, ActorType: ActorAgent, ActorID: "agent-1",
		Action: "assistant.drafted_reply", TargetType: "draft", TargetID: ids.New(),
		Outcome: AuditSucceeded, Reason: "policy allowed it", Metadata: AuditMetadata{Confidence: &confidence},
	}); err != nil {
		t.Fatalf("AppendAudit: %v", err)
	}
	if _, err := s.repo.AppendAudit(s.ctx, s.pool, AuditEvent{
		OrgID: agg.Organization.ID, ActorType: ActorUser, Action: "", TargetType: "x", TargetID: ids.New(),
	}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("blank action err = %v, want ErrInvalidInput", err)
	}
	if _, err := s.repo.AppendAudit(s.ctx, s.pool, AuditEvent{
		OrgID: agg.Organization.ID, ActorType: ActorUser, Action: "x", TargetType: "x", TargetID: "not-a-uuid",
	}); err == nil {
		t.Fatal("AppendAudit accepted a malformed target id")
	}
	// A read of one tenant can never return another's row, even by target id.
	rows, err := s.repo.ListAudit(s.ctx, s.pool, agg.Organization.ID, AuditFilter{ActorTypes: []ActorType{ActorAgent}})
	if err != nil {
		t.Fatalf("ListAudit: %v", err)
	}
	if len(rows) != 1 || rows[0].ActorType != ActorAgent {
		t.Fatalf("rows = %+v, want the one agent event", rows)
	}
}

// TestIntegrationSupabaseAssertionResolvesToUser is the supabase-mode path that
// does not need a live project: a locally signed token attaches exactly one user
// row, and the principal it produces is authorized the same way an app-mode one
// is.
func TestIntegrationSupabaseAssertionResolvesToUser(t *testing.T) {
	s := newStack(t)
	subject := ids.New()
	email := unique(t, "external") + "@example.com"
	secret := "integration-jwt-secret-value"
	issuer := "https://integration-project.supabase.co"

	verifier, err := NewSupabaseTokenVerifier(config.Auth{SupabaseURL: issuer, SupabaseJWT: secret}, s.svc.clk)
	if err != nil {
		t.Fatalf("NewSupabaseTokenVerifier: %v", err)
	}
	token := signJWTWith(t, secret, map[string]any{"alg": "HS256", "typ": "JWT"}, map[string]any{
		"sub":   subject,
		"email": strings.ToUpper(email),
		"iss":   issuer,
		"exp":   s.svc.clk.Now().Add(time.Hour).Unix(),
	})

	principal, err := s.svc.AuthenticateAssertion(s.ctx, verifier, token)
	if err != nil {
		t.Fatalf("AuthenticateAssertion: %v", err)
	}
	if principal.UserID == "" || principal.SessionID != "" {
		t.Fatalf("principal = %+v, want a user id and no app session", principal)
	}
	if len(principal.OrgIDs()) != 0 {
		t.Fatalf("a brand new external identity already has scope: %v", principal.OrgIDs())
	}

	user, err := s.repo.GetUserByAuthSubject(s.ctx, s.pool, subject)
	if err != nil {
		t.Fatalf("GetUserByAuthSubject: %v", err)
	}
	if user.Email != NormalizeEmail(email) {
		t.Errorf("email = %q, want the normalized claim", user.Email)
	}
	if user.PasswordHash != "" {
		t.Error("an external identity was given a password hash")
	}

	// Steady state is a read: a second assertion must not create a second row.
	if _, err := s.svc.AuthenticateAssertion(s.ctx, verifier, token); err != nil {
		t.Fatalf("second AuthenticateAssertion: %v", err)
	}
	var count int
	if err := s.f.Pool.QueryRow(s.ctx, `SELECT count(*) FROM users WHERE auth_subject = $1`, subject).Scan(&count); err != nil {
		t.Fatalf("count users: %v", err)
	}
	if count != 1 {
		t.Fatalf("users for subject = %d, want 1", count)
	}

	// Attach the external identity to a tenant, then show the shared authorization
	// path works for it.
	orgEmail := unique(t, "supaowner") + "@example.com"
	agg := s.createOrg(t, orgEmail)
	ownerPrincipal := s.principalFor(t, orgEmail)
	if _, err := s.svc.InviteMember(s.ctx, ownerPrincipal, agg.Organization.ID, user.Email, RoleAdmin); err != nil {
		t.Fatalf("InviteMember: %v", err)
	}
	s.f.Exec(t, s.ctx, `UPDATE organization_memberships SET status = 'active' WHERE org_id = $1::uuid AND user_id = $2::uuid`,
		agg.Organization.ID, user.ID)

	external, err := s.svc.AuthenticateAssertion(s.ctx, verifier, token)
	if err != nil {
		t.Fatalf("AuthenticateAssertion after membership: %v", err)
	}
	if !external.Can(agg.Organization.ID, ActionChannelManage) {
		t.Fatal("external admin denied channel.manage")
	}
	if external.Can(agg.Organization.ID, ActionOrgManage) {
		t.Fatal("external admin granted org.manage")
	}
	if err := s.svc.Authorize(s.ctx, external, agg.Organization.ID, ActionOrgManage); !errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("Authorize err = %v, want ErrPermissionDenied", err)
	}

	// A subject collision must not silently reattach a different identity.
	if _, err := s.repo.UpsertUserByAuthSubject(s.ctx, s.pool, User{
		Email: orgEmail, AuthSubject: ids.New(),
	}); !errors.Is(err, ErrDuplicateEmail) {
		t.Fatalf("err = %v, want ErrDuplicateEmail", err)
	}
}

// TestIntegrationUnscopedLookupsReportNotFound keeps the "no rows" contract
// distinguishable from a database failure.
func TestIntegrationUnscopedLookupsReportNotFound(t *testing.T) {
	s := newStack(t)
	if _, err := s.repo.GetOrganization(s.ctx, s.pool, ids.New()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetOrganization err = %v, want ErrNotFound", err)
	}
	if _, err := s.repo.GetUser(s.ctx, s.pool, ids.New()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetUser err = %v, want ErrNotFound", err)
	}
	if _, err := s.repo.GetUserByEmail(s.ctx, s.pool, "nobody-again@example.com"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetUserByEmail err = %v, want ErrNotFound", err)
	}
	if _, err := s.repo.GetSession(s.ctx, s.pool, ids.New()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetSession err = %v, want ErrNotFound", err)
	}
	if err := s.repo.TouchSession(s.ctx, s.pool, ids.New(), time.Now().UTC()); !errors.Is(err, ErrSessionExpired) {
		t.Fatalf("TouchSession err = %v, want ErrSessionExpired", err)
	}
	if err := s.repo.RevokeSession(s.ctx, s.pool, ids.New(), time.Now().UTC()); !errors.Is(err, ErrSessionExpired) {
		t.Fatalf("RevokeSession err = %v, want ErrSessionExpired", err)
	}
	// An invalid identifier is refused as input, not passed to Postgres as a type
	// error that would look like an outage.
	if _, err := s.repo.GetOrganization(s.ctx, s.pool, "not-a-uuid"); err == nil {
		t.Fatal("GetOrganization accepted a malformed id")
	}
}

// TestIntegrationRepositoryRunsInsideCallerTransaction proves the aggregate
// helper joins a transaction it was handed instead of committing independently:
// a rolled-back caller transaction leaves nothing behind.
func TestIntegrationRepositoryRunsInsideCallerTransaction(t *testing.T) {
	f := dbtest.New(t)
	repo := NewRepository(f.DB)
	ctx, tx := f.Tx(t)

	slug := unique(t, "rolled-back")
	agg, err := repo.CreateOrganizationWithOwner(ctx, tx, CreateOrganizationInput{
		Organization: Organization{ID: ids.New(), Name: "Rollback", Slug: slug, Timezone: DefaultTimezone},
		Owner:        User{ID: ids.New(), Email: slug + "@example.com", DisplayName: "R", PasswordHash: mustHash(t, testPassword), Status: UserActive},
	})
	if err != nil {
		t.Fatalf("CreateOrganizationWithOwner: %v", err)
	}
	if _, err := repo.AppendAudit(ctx, tx, AuditEvent{
		OrgID: agg.Organization.ID, ActorType: ActorSystem, ActorID: "test",
		Action: "organization.created", TargetType: "organization", TargetID: agg.Organization.ID,
	}); err != nil {
		t.Fatalf("AppendAudit: %v", err)
	}

	// Visible inside the transaction...
	if _, err := repo.GetOrganization(ctx, tx, agg.Organization.ID); err != nil {
		t.Fatalf("GetOrganization inside tx: %v", err)
	}
	// ...and invisible outside it, which is what "the caller's transaction" means.
	var count int
	if err := f.Pool.QueryRow(ctx, `SELECT count(*) FROM organizations WHERE id = $1::uuid`, agg.Organization.ID).Scan(&count); err != nil {
		t.Fatalf("count: %v", err)
	}
	if count != 0 {
		t.Fatalf("organization %s is visible outside the transaction: the helper committed on its own", agg.Organization.ID)
	}
}

// mustHash encodes a shared test credential. Hashing once per call rather than
// per user keeps the suite at a few seconds, since argon2id costs about 200ms by
// design and these tests are about SQL, not the KDF.
func mustHash(t *testing.T, password string) string {
	t.Helper()
	hash, err := EncodePassword(password)
	if err != nil {
		t.Fatalf("EncodePassword: %v", err)
	}
	return hash
}
