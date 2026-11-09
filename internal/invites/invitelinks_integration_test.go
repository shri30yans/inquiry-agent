//go:build integration

package invites

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/accounts"
	"github.com/zyphrlabs/inquiry-agent/internal/identity"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/clock"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/dbtest"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

type Principal = identity.Principal
type Role = identity.Role

const (
	RoleAgent           = identity.RoleAgent
	RoleAdmin           = identity.RoleAdmin
	RoleOwner           = identity.RoleOwner
	ActionInboxReply    = identity.ActionInboxReply
	ActionChannelManage = identity.ActionChannelManage
)

var ErrPermissionDenied = identity.ErrPermissionDenied

type stack struct {
	f       *dbtest.Fixture
	repo    *accounts.Repository
	svc     *accounts.Service
	invites *Service
	pool    db.Querier
	ctx     context.Context
}

func newStack(t *testing.T) *stack {
	t.Helper()
	f := dbtest.New(t)
	repo := accounts.NewRepository(f.DB)
	svc, err := accounts.NewService(repo, f.Pool, f.DB, clock.Real{}, nil)
	if err != nil {
		t.Fatalf("accounts.NewService: %v", err)
	}
	inviteService, err := NewService(&Repository{}, testInviteAccountAccess{repo}, svc, f.Pool, f.DB, clock.Real{})
	if err != nil {
		t.Fatalf("invites.NewService: %v", err)
	}
	ctx := context.Background()
	return &stack{f: f, repo: repo, svc: svc, invites: inviteService, pool: f.Pool, ctx: ctx}
}

func unique(t *testing.T, prefix string) string {
	t.Helper()
	token, err := ids.RandomToken(8)
	if err != nil {
		t.Fatalf("RandomToken: %v", err)
	}
	return prefix + "-" + token
}

func (s *stack) createOrg(t *testing.T, email string) accounts.OrganizationAggregate {
	t.Helper()
	slug := unique(t, "org")
	org, err := s.svc.CreateOrganization(s.ctx, accounts.SystemActor("invite-test"), accounts.NewOrganizationInput{
		Name: "Invite test " + slug, Slug: slug, Timezone: "UTC", OwnerEmail: email, OwnerDisplayName: "Owner", OwnerAuthSubject: ids.New(),
	})
	if err != nil {
		t.Fatalf("CreateOrganization: %v", err)
	}
	return org
}

func (s *stack) principalFor(t *testing.T, email string) Principal {
	t.Helper()
	user, err := s.repo.GetUserByEmail(s.ctx, s.pool, email)
	if err != nil {
		t.Fatalf("GetUserByEmail: %v", err)
	}
	principal, err := s.svc.Principal(s.ctx, user.ID)
	if err != nil {
		t.Fatalf("Principal: %v", err)
	}
	return principal
}

func (s *stack) mustPrincipalFor(t *testing.T, userID string) Principal {
	t.Helper()
	principal, err := s.svc.Principal(s.ctx, userID)
	if err != nil {
		t.Fatalf("Principal: %v", err)
	}
	return principal
}

func (s *stack) auditActions(t *testing.T, orgID string) []string {
	t.Helper()
	events, err := s.repo.ListAudit(s.ctx, s.pool, orgID, accounts.AuditFilter{})
	if err != nil {
		t.Fatalf("ListAudit: %v", err)
	}
	var actions []string
	for _, event := range events {
		actions = append(actions, event.Action)
	}
	return actions
}

func (s *stack) provisionUser(t *testing.T, prefix string) Principal {
	t.Helper()
	email := unique(t, prefix) + "@example.com"
	user, err := s.repo.CreateUser(s.ctx, s.pool, accounts.User{Email: email, DisplayName: "Teammate", AuthSubject: ids.New()})
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	return s.mustPrincipalFor(t, user.ID)
}

type testInviteAccountAccess struct{ repo *accounts.Repository }

func (a testInviteAccountAccess) LockUser(ctx context.Context, q db.Querier, id string) (User, error) {
	user, err := a.repo.LockUserForAccount(ctx, q, id)
	return User{ID: user.ID, Disabled: user.IsDisabled()}, inviteAccountError(err)
}
func (a testInviteAccountAccess) LockMembership(ctx context.Context, q db.Querier, userID, orgID string) (Membership, error) {
	membership, err := a.repo.LockUserMembership(ctx, q, userID, orgID)
	return testInviteMembership(membership), inviteAccountError(err)
}
func (a testInviteAccountAccess) LockOrganization(ctx context.Context, q db.Querier, id string) (Organization, error) {
	org, err := a.repo.LockOrganization(ctx, q, id)
	return testInviteOrganization(org), inviteAccountError(err)
}
func (a testInviteAccountAccess) DefaultAccount(ctx context.Context, q db.Querier, userID string) (string, error) {
	orgID, err := a.repo.DefaultAccountOrg(ctx, q, userID)
	return orgID, inviteAccountError(err)
}
func (a testInviteAccountAccess) SetAccount(ctx context.Context, q db.Querier, userID, orgID string) error {
	return inviteAccountError(a.repo.SetUserAccount(ctx, q, userID, orgID))
}
func (a testInviteAccountAccess) LockOwners(ctx context.Context, q db.Querier, orgID string) ([]Membership, error) {
	owners, err := a.repo.LockOwnerMemberships(ctx, q, orgID)
	out := make([]Membership, 0, len(owners))
	for _, owner := range owners {
		out = append(out, testInviteMembership(owner))
	}
	return out, inviteAccountError(err)
}
func (a testInviteAccountAccess) GetMembership(ctx context.Context, q db.Querier, orgID, userID string) (Membership, error) {
	membership, err := a.repo.GetMembership(ctx, q, orgID, userID)
	return testInviteMembership(membership), inviteAccountError(err)
}
func (a testInviteAccountAccess) CreateMembership(ctx context.Context, q db.Querier, m Membership) (Membership, error) {
	status := accounts.MembershipRevoked
	if m.Active {
		status = accounts.MembershipActive
	}
	created, err := a.repo.CreateMembership(ctx, q, accounts.Membership{
		OrgID: m.OrgID, UserID: m.UserID, Role: m.Role, Status: status, InvitedBy: m.InvitedBy,
	})
	return testInviteMembership(created), inviteAccountError(err)
}
func (a testInviteAccountAccess) UpdateMembershipRole(ctx context.Context, q db.Querier, orgID, userID string, role identity.Role) (Membership, error) {
	membership, err := a.repo.UpdateMembershipRole(ctx, q, orgID, userID, role)
	return testInviteMembership(membership), inviteAccountError(err)
}
func (a testInviteAccountAccess) UpdateMembershipStatus(ctx context.Context, q db.Querier, orgID, userID string, active bool) (Membership, error) {
	status := accounts.MembershipRevoked
	if active {
		status = accounts.MembershipActive
	}
	membership, err := a.repo.UpdateMembershipStatus(ctx, q, orgID, userID, status)
	return testInviteMembership(membership), inviteAccountError(err)
}
func (a testInviteAccountAccess) GetOrganization(ctx context.Context, q db.Querier, id string) (Organization, error) {
	org, err := a.repo.GetOrganization(ctx, q, id)
	return testInviteOrganization(org), inviteAccountError(err)
}
func (a testInviteAccountAccess) AppendAudit(ctx context.Context, q db.Querier, event AuditRecord) error {
	_, err := a.repo.AppendAudit(ctx, q, accounts.AuditEvent{
		OrgID: event.OrgID, ActorType: accounts.ActorUser, ActorID: event.ActorID,
		Action: event.Action, TargetType: event.TargetType, TargetID: event.TargetID,
		Outcome: accounts.AuditSucceeded, Reason: event.Reason,
		CorrelationID: event.CorrelationID, RequestID: event.RequestID,
		Metadata:  accounts.AuditMetadata{Role: event.Metadata.Role, UserID: event.Metadata.UserID},
		CreatedAt: event.CreatedAt,
	})
	return inviteAccountError(err)
}

func testInviteMembership(m accounts.Membership) Membership {
	return Membership{ID: m.ID, OrgID: m.OrgID, UserID: m.UserID, InvitedBy: m.InvitedBy, Role: m.Role, Active: m.IsActive()}
}

func testInviteOrganization(org accounts.Organization) Organization {
	return Organization{ID: org.ID, Name: org.Name, Selectable: org.Status == accounts.OrgStatusDraft || org.Status == accounts.OrgStatusActive}
}

func inviteAccountError(err error) error {
	switch {
	case errors.Is(err, accounts.ErrNotFound):
		return ErrNotFound
	case errors.Is(err, accounts.ErrNotMember):
		return ErrNotMember
	case errors.Is(err, accounts.ErrAlreadyMember):
		return ErrAlreadyMember
	case errors.Is(err, accounts.ErrOrgInactive):
		return ErrOrgInactive
	case errors.Is(err, identity.ErrUserDisabled):
		return ErrUserDisabled
	default:
		return err
	}
}

func TestIntegrationInviteLinkLifecycle(t *testing.T) {
	s := newStack(t)
	ownerEmail := unique(t, "owner") + "@example.com"
	agg := s.createOrg(t, ownerEmail)
	orgID := agg.Organization.ID
	owner := s.principalFor(t, ownerEmail)

	issued, err := s.invites.CreateInviteLink(s.ctx, owner, orgID, RoleAgent, "  Front desk  ")
	if err != nil {
		t.Fatalf("CreateInviteLink: %v", err)
	}
	if issued.Token == "" || issued.Note != "Front desk" || issued.Role != RoleAgent {
		t.Fatalf("issued link = %+v, want a token, trimmed note and agent role", issued)
	}

	open, err := s.invites.ListOpenInviteLinks(s.ctx, owner, orgID)
	if err != nil || len(open) != 1 || open[0].ID != issued.ID {
		t.Fatalf("ListOpenInviteLinks = %+v (%v), want the issued link", open, err)
	}

	preview, err := s.invites.PreviewInviteLink(s.ctx, issued.Token)
	if err != nil || preview.OrganizationName != agg.Organization.Name || preview.Role != RoleAgent {
		t.Fatalf("PreviewInviteLink = %+v (%v), want workspace name and agent role", preview, err)
	}

	teammate := s.provisionUser(t, "teammate")
	if len(teammate.OrgIDs()) != 0 {
		t.Fatalf("a registered user without a link has scope: %v", teammate.OrgIDs())
	}
	membership, err := s.invites.AcceptInviteLink(s.ctx, teammate, issued.Token)
	if err != nil {
		t.Fatalf("AcceptInviteLink: %v", err)
	}
	if membership.Role != RoleAgent || !membership.IsActive() {
		t.Fatalf("membership = %+v, want active agent", membership)
	}
	current, err := s.svc.CurrentAccount(s.ctx, teammate)
	if err != nil || current.Account.ID != orgID {
		t.Fatalf("accepted invite did not select its account: %+v (%v), want %s", current, err, orgID)
	}
	teammate = s.mustPrincipalFor(t, teammate.UserID)
	if !teammate.Can(orgID, ActionInboxReply) || teammate.Can(orgID, ActionChannelManage) {
		t.Fatal("accepted agent does not have exactly agent permissions")
	}

	workspaces, err := s.svc.Workspaces(s.ctx, teammate)
	if err != nil || len(workspaces) != 1 || workspaces[0].Organization.ID != orgID || workspaces[0].Role != RoleAgent {
		t.Fatalf("Workspaces = %+v (%v), want the joined workspace as agent", workspaces, err)
	}

	otherOrg := s.createOrg(t, unique(t, "later-owner")+"@example.com")
	if _, err := s.repo.CreateMembership(s.ctx, s.pool, accounts.Membership{OrgID: otherOrg.Organization.ID, UserID: teammate.UserID, Role: RoleAgent, Status: accounts.MembershipActive}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.svc.SelectAccount(s.ctx, teammate, otherOrg.Organization.ID); err != nil {
		t.Fatalf("select later account: %v", err)
	}
	replay, err := s.invites.AcceptInviteLink(s.ctx, teammate, issued.Token)
	if err != nil || replay.ID != membership.ID || replay.UserID != teammate.UserID {
		t.Fatalf("same-user acceptance replay = %+v (%v), want existing membership %s", replay, err, membership.ID)
	}
	current, err = s.svc.CurrentAccount(s.ctx, teammate)
	if err != nil || current.Account.ID != otherOrg.Organization.ID {
		t.Fatalf("acceptance replay changed later account selection: %+v (%v), want %s", current, err, otherOrg.Organization.ID)
	}

	// Single use: a second person cannot reuse the link.
	other := s.provisionUser(t, "other")
	if _, err := s.invites.AcceptInviteLink(s.ctx, other, issued.Token); !errors.Is(err, ErrInviteLinkUnusable) {
		t.Fatalf("second accept err = %v, want ErrInviteLinkUnusable", err)
	}
	if _, err := s.invites.PreviewInviteLink(s.ctx, issued.Token); !errors.Is(err, ErrInviteLinkUnusable) {
		t.Fatalf("preview after accept err = %v, want ErrInviteLinkUnusable", err)
	}
	if open, _ := s.invites.ListOpenInviteLinks(s.ctx, owner, orgID); len(open) != 0 {
		t.Fatalf("accepted link still listed as open: %+v", open)
	}

	actions := s.auditActions(t, orgID)
	for _, want := range []string{"invitation.created", "invitation.accepted"} {
		if !slices.Contains(actions, want) {
			t.Fatalf("audit actions %v missing %s", actions, want)
		}
	}
}

func TestIntegrationInviteLinkRequiresOwner(t *testing.T) {
	s := newStack(t)
	ownerEmail := unique(t, "owner") + "@example.com"
	agg := s.createOrg(t, ownerEmail)
	owner := s.principalFor(t, ownerEmail)

	adminLink, err := s.invites.CreateInviteLink(s.ctx, owner, agg.Organization.ID, RoleAdmin, "")
	if err != nil {
		t.Fatalf("CreateInviteLink: %v", err)
	}
	admin := s.provisionUser(t, "admin")
	if _, err := s.invites.AcceptInviteLink(s.ctx, admin, adminLink.Token); err != nil {
		t.Fatalf("AcceptInviteLink: %v", err)
	}
	admin = s.mustPrincipalFor(t, admin.UserID)

	if _, err := s.invites.CreateInviteLink(s.ctx, admin, agg.Organization.ID, RoleAgent, ""); !errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("admin CreateInviteLink err = %v, want ErrPermissionDenied", err)
	}
	if _, err := s.invites.ListOpenInviteLinks(s.ctx, admin, agg.Organization.ID); !errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("admin ListOpenInviteLinks err = %v, want ErrPermissionDenied", err)
	}

	otherOwnerEmail := unique(t, "other-owner") + "@example.com"
	s.createOrg(t, otherOwnerEmail)
	otherOwner := s.principalFor(t, otherOwnerEmail)
	if _, err := s.invites.CreateInviteLink(s.ctx, otherOwner, agg.Organization.ID, RoleAgent, ""); !errors.Is(err, identity.ErrNotMember) {
		t.Fatalf("cross-tenant CreateInviteLink err = %v, want ErrNotMember", err)
	}
	if err := s.invites.RevokeInviteLink(s.ctx, otherOwner, agg.Organization.ID, adminLink.ID); !errors.Is(err, identity.ErrNotMember) {
		t.Fatalf("cross-tenant RevokeInviteLink err = %v, want ErrNotMember", err)
	}
}

func TestIntegrationInviteLinkRevokedAndExpired(t *testing.T) {
	s := newStack(t)
	ownerEmail := unique(t, "owner") + "@example.com"
	agg := s.createOrg(t, ownerEmail)
	orgID := agg.Organization.ID
	owner := s.principalFor(t, ownerEmail)
	teammate := s.provisionUser(t, "teammate")

	revoked, err := s.invites.CreateInviteLink(s.ctx, owner, orgID, RoleAgent, "")
	if err != nil {
		t.Fatalf("CreateInviteLink: %v", err)
	}
	if err := s.invites.RevokeInviteLink(s.ctx, owner, orgID, revoked.ID); err != nil {
		t.Fatalf("RevokeInviteLink: %v", err)
	}
	if _, err := s.invites.AcceptInviteLink(s.ctx, teammate, revoked.Token); !errors.Is(err, ErrInviteLinkUnusable) {
		t.Fatalf("accept revoked err = %v, want ErrInviteLinkUnusable", err)
	}
	if err := s.invites.RevokeInviteLink(s.ctx, owner, orgID, revoked.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("revoke twice err = %v, want ErrNotFound", err)
	}

	expiring, err := s.invites.CreateInviteLink(s.ctx, owner, orgID, RoleAgent, "")
	if err != nil {
		t.Fatalf("CreateInviteLink: %v", err)
	}
	later, err := NewService(&Repository{}, testInviteAccountAccess{s.repo}, s.svc, s.f.Pool, s.f.DB, clock.NewFake(time.Now().Add(InviteLinkTTL+time.Hour)))
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	if _, err := later.AcceptInviteLink(s.ctx, teammate, expiring.Token); !errors.Is(err, ErrInviteLinkUnusable) {
		t.Fatalf("accept expired err = %v, want ErrInviteLinkUnusable", err)
	}
	if _, err := s.invites.AcceptInviteLink(s.ctx, teammate, "not-a-real-token"); !errors.Is(err, ErrInviteLinkUnusable) {
		t.Fatalf("accept unknown token err = %v, want ErrInviteLinkUnusable", err)
	}
}

func TestIntegrationInviteLinkExistingMember(t *testing.T) {
	s := newStack(t)
	ownerEmail := unique(t, "owner") + "@example.com"
	agg := s.createOrg(t, ownerEmail)
	orgID := agg.Organization.ID
	owner := s.principalFor(t, ownerEmail)

	link, err := s.invites.CreateInviteLink(s.ctx, owner, orgID, RoleAdmin, "")
	if err != nil {
		t.Fatalf("CreateInviteLink: %v", err)
	}
	// The owner is already active: accepting must not demote them or consume the link.
	if _, err := s.invites.AcceptInviteLink(s.ctx, owner, link.Token); !errors.Is(err, ErrAlreadyMember) {
		t.Fatalf("owner accept err = %v, want ErrAlreadyMember", err)
	}
	current, err := s.repo.GetMembership(s.ctx, s.pool, orgID, owner.UserID)
	if err != nil || current.Role != RoleOwner {
		t.Fatalf("owner membership = %+v (%v), want unchanged owner", current, err)
	}
	if _, err := s.invites.PreviewInviteLink(s.ctx, link.Token); err != nil {
		t.Fatalf("link consumed by an existing member: %v", err)
	}

	// A revoked member can be brought back with a new link, with the link's role.
	former := s.provisionUser(t, "former")
	agentLink, err := s.invites.CreateInviteLink(s.ctx, owner, orgID, RoleAgent, "")
	if err != nil {
		t.Fatalf("CreateInviteLink: %v", err)
	}
	if _, err := s.invites.AcceptInviteLink(s.ctx, former, agentLink.Token); err != nil {
		t.Fatalf("AcceptInviteLink: %v", err)
	}
	if _, err := s.svc.RevokeMembership(s.ctx, owner, orgID, former.UserID); err != nil {
		t.Fatalf("RevokeMembership: %v", err)
	}
	if _, err := s.invites.AcceptInviteLink(s.ctx, former, agentLink.Token); !errors.Is(err, ErrNotMember) {
		t.Fatalf("same-user replay after membership revocation = %v, want ErrNotMember", err)
	}
	revoked, err := s.repo.GetMembership(s.ctx, s.pool, orgID, former.UserID)
	if err != nil || revoked.IsActive() {
		t.Fatalf("membership after replay = %+v (%v), want it to remain revoked", revoked, err)
	}
	reinstated, err := s.invites.AcceptInviteLink(s.ctx, former, link.Token)
	if err != nil {
		t.Fatalf("reinstate with admin link: %v", err)
	}
	if reinstated.Role != RoleAdmin || !reinstated.IsActive() {
		t.Fatalf("reinstated membership = %+v, want active admin", reinstated)
	}
}
