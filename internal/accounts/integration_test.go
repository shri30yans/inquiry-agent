//go:build integration

package accounts

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/zyphrlabs/inquiry-agent/internal/identity"
	"github.com/zyphrlabs/inquiry-agent/internal/invites"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/clock"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/dbtest"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/observability"
)

type Principal = identity.Principal
type Role = identity.Role

const (
	RoleOwner           = identity.RoleOwner
	RoleAdmin           = identity.RoleAdmin
	RoleAgent           = identity.RoleAgent
	ActionInboxRead     = identity.ActionInboxRead
	ActionInboxReply    = identity.ActionInboxReply
	ActionOrgManage     = identity.ActionOrgManage
	ActionAgentManage   = identity.ActionAgentManage
	ActionChannelManage = identity.ActionChannelManage
)

var (
	ErrPermissionDenied   = identity.ErrPermissionDenied
	ErrInviteLinkUnusable = invites.ErrInviteLinkUnusable
)

// Why these tests commit instead of rolling back:
//
// audit_events cannot be deleted (a trigger rejects DELETE, including the cascade
// from organizations), so a test that writes an audit row cannot clean up after
// itself by deleting the tenant. Every row these tests create therefore carries a
// random suffix and is addressed by id, which makes cross-test interference
// impossible without needing a delete path the schema deliberately forbids.

type stack struct {
	f       *dbtest.Fixture
	repo    *Repository
	svc     *Service
	auth    *identity.Service
	invites *invites.Service
	pool    db.Querier
	ctx     context.Context
}

func newStack(t *testing.T) *stack {
	t.Helper()
	f := dbtest.New(t)
	repo := NewRepository(f.DB)
	svc, err := NewService(repo, f.Pool, f.DB, clock.Real{}, nil)
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	auth, err := identity.NewService(svc)
	if err != nil {
		t.Fatalf("identity.NewService: %v", err)
	}
	inviteService, err := invites.NewService(&invites.Repository{}, testInviteAccountAccess{repo}, svc, f.Pool, f.DB, clock.Real{})
	if err != nil {
		t.Fatalf("invites.NewService: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	return &stack{f: f, repo: repo, svc: svc, auth: auth, invites: inviteService, pool: f.Pool, ctx: ctx}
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
		OwnerAuthSubject: ids.New(),
	})
	if err != nil {
		t.Fatalf("CreateOrganization: %v", err)
	}
	return agg
}

// principalFor resolves an already-provisioned test identity.
func (s *stack) principalFor(t *testing.T, email string) identity.Principal {
	t.Helper()
	user, err := s.repo.GetUserByEmail(s.ctx, s.pool, email)
	if err != nil {
		t.Fatalf("GetUserByEmail: %v", err)
	}
	p, err := s.svc.Principal(s.ctx, user.ID)
	if err != nil {
		t.Fatalf("Principal: %v", err)
	}
	return p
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
		Name:             "Duplicate " + secondSlug,
		Slug:             secondSlug,
		OwnerEmail:       email,
		OwnerAuthSubject: ids.New(),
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
	if _, err := s.invites.CreateInviteLink(s.ctx, alphaPrincipal, beta.Organization.ID, RoleAdmin, ""); !errors.Is(err, identity.ErrNotMember) {
		t.Fatalf("cross-tenant CreateInviteLink err = %v, want ErrNotMember", err)
	}
	if err := s.svc.Authorize(s.ctx, alphaPrincipal, beta.Organization.ID, ActionInboxRead); !errors.Is(err, identity.ErrNotMember) {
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
	byAction, err := s.repo.ListAudit(s.ctx, s.pool, alpha.Organization.ID, AuditFilter{Actions: []string{"invitation.created"}})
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
	s.f.Exec(t, s.ctx, `INSERT INTO users (id, email, display_name, auth_subject) VALUES ($1::uuid, $2, 'Second', $3)`,
		ids.New(), secondEmail, ids.New())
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

	// An unaccepted invite link does not count as another owner.
	issued, err := s.invites.CreateInviteLink(s.ctx, principal, agg.Organization.ID, RoleOwner, "")
	if err != nil {
		t.Fatalf("CreateInviteLink: %v", err)
	}
	if _, err := s.svc.ChangeRole(s.ctx, principal, agg.Organization.ID, agg.Owner.ID, RoleAdmin); !errors.Is(err, ErrLastOwner) {
		t.Fatalf("demote owner with only an unaccepted link err = %v, want ErrLastOwner", err)
	}
	secondPrincipal, err := s.svc.Principal(s.ctx, second.ID)
	if err != nil {
		t.Fatalf("Principal for second user: %v", err)
	}
	if len(secondPrincipal.OrgIDs()) != 0 {
		t.Fatalf("an invited membership granted scope: %v", secondPrincipal.OrgIDs())
	}
	if _, err := s.invites.AcceptInviteLink(s.ctx, secondPrincipal, issued.Token); err != nil {
		t.Fatalf("AcceptInviteLink: %v", err)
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
	for _, want := range []string{"organization.created", "invitation.created", "invitation.accepted", "membership.role_changed", "membership.revoked"} {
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
	s.f.Exec(t, s.ctx, `INSERT INTO users (id, email, display_name, auth_subject) VALUES ($1::uuid, $2, 'Owner B', $3)`,
		ids.New(), ownerB, ids.New())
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
	principal := principalForMemberships(agg.Owner.ID, "Owner A", owners)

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
	s.f.Exec(t, s.ctx, `INSERT INTO users (id, email, display_name, auth_subject) VALUES ($1::uuid, $2, 'Agent', $3)`,
		ids.New(), agentEmail, ids.New())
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
	agentPrincipal := principalForMemberships(agent.ID, "Agent", []Membership{agentMembership})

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
	if err := s.svc.Authorize(ctx, agentPrincipal, agg.Organization.ID, ActionAgentManage); !errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("Authorize err = %v, want ErrPermissionDenied", err)
	}
	// A stranger to the tenant is refused with the other sentinel.
	stranger := identity.NewPrincipal(ids.New(), "Stranger", nil)
	if err := s.svc.Authorize(ctx, stranger, agg.Organization.ID, ActionInboxRead); !errors.Is(err, identity.ErrNotMember) {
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
	if e := byActor[agent.ID]; e.Reason == "" || !strings.Contains(e.Reason, string(ActionAgentManage)) {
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

type fixedVerifier struct{ user identity.VerifiedToken }

func (v fixedVerifier) VerifyToken(context.Context, string) (identity.VerifiedToken, error) {
	return v.user, nil
}

const verifiedTestToken = "already-verified-test-token"

// TestIntegrationSupabaseAssertionResolvesToUser exercises the identity mapping
// after a token has been verified by the provider, without needing a live project.
func TestIntegrationSupabaseAssertionResolvesToUser(t *testing.T) {
	s := newStack(t)
	subject := ids.New()
	email := unique(t, "external") + "@example.com"
	verifier := fixedVerifier{user: identity.VerifiedToken{Subject: subject, Email: strings.ToUpper(email), DisplayName: "External User"}}

	principal, err := s.auth.AuthenticateAssertion(s.ctx, verifier, verifiedTestToken)
	if err != nil {
		t.Fatalf("AuthenticateAssertion: %v", err)
	}
	if principal.UserID == "" {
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

	// Steady state is a read: a second assertion must not create a second row.
	if _, err := s.auth.AuthenticateAssertion(s.ctx, verifier, verifiedTestToken); err != nil {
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
	external, err := s.auth.AuthenticateAssertion(s.ctx, verifier, verifiedTestToken)
	if err != nil {
		t.Fatalf("AuthenticateAssertion after membership: %v", err)
	}
	issued, err := s.invites.CreateInviteLink(s.ctx, ownerPrincipal, agg.Organization.ID, RoleAdmin, "")
	if err != nil {
		t.Fatalf("CreateInviteLink: %v", err)
	}
	if _, err := s.invites.AcceptInviteLink(s.ctx, external, issued.Token); err != nil {
		t.Fatalf("AcceptInviteLink: %v", err)
	}
	external, err = s.auth.AuthenticateAssertion(s.ctx, verifier, verifiedTestToken)
	if err != nil {
		t.Fatalf("AuthenticateAssertion after invitation: %v", err)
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

func TestIntegrationSupabaseAssertionReclaimsLegacyProfileByVerifiedEmail(t *testing.T) {
	s := newStack(t)
	legacyID := ids.New()
	email := unique(t, "legacy") + "@example.com"
	slug := unique(t, "legacy-workspace")
	org, err := s.repo.CreateOrganization(s.ctx, s.pool, Organization{
		Name: "Legacy workspace", Slug: slug, Timezone: "UTC",
	})
	if err != nil {
		t.Fatalf("CreateOrganization: %v", err)
	}
	if _, err := s.pool.Exec(s.ctx, `INSERT INTO users(id,email,display_name,status) VALUES($1::uuid,$2,$3,'active')`, legacyID, email, "Legacy owner"); err != nil {
		t.Fatalf("insert legacy profile: %v", err)
	}
	if _, err := s.repo.CreateMembership(s.ctx, s.pool, Membership{
		OrgID: org.ID, UserID: legacyID, Role: RoleOwner, Status: MembershipActive,
	}); err != nil {
		t.Fatalf("CreateMembership: %v", err)
	}

	subject := ids.New()
	verifier := fixedVerifier{user: identity.VerifiedToken{
		Subject: subject, Email: strings.ToUpper(email), DisplayName: "Confirmed owner",
	}}
	principal, err := s.auth.AuthenticateAssertion(s.ctx, verifier, verifiedTestToken)
	if err != nil {
		t.Fatalf("AuthenticateAssertion: %v", err)
	}
	role, member := principal.RoleIn(org.ID)
	if principal.UserID != legacyID || !member || role != RoleOwner {
		t.Fatalf("principal = %+v, want legacy profile and workspace owner access", principal)
	}
	profile, err := s.repo.GetUser(s.ctx, s.pool, legacyID)
	if err != nil {
		t.Fatalf("GetUser: %v", err)
	}
	if profile.AuthSubject != subject || profile.DisplayName != "Confirmed owner" {
		t.Fatalf("profile = %+v, want verified subject and display name", profile)
	}

	conflict := fixedVerifier{user: identity.VerifiedToken{Subject: ids.New(), Email: email, DisplayName: "Other account"}}
	if _, err := s.auth.AuthenticateAssertion(s.ctx, conflict, verifiedTestToken); !errors.Is(err, identity.ErrAuthLinkConflict) {
		t.Fatalf("second subject for verified email err = %v, want ErrAuthLinkConflict", err)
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
		Owner:        User{ID: ids.New(), Email: slug + "@example.com", DisplayName: "R", AuthSubject: ids.New(), Status: UserActive},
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
