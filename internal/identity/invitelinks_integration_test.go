//go:build integration

package identity

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/clock"
)

func (s *stack) registerUser(t *testing.T, prefix string) Principal {
	t.Helper()
	email := unique(t, prefix) + "@example.com"
	user, err := s.svc.RegisterUser(s.ctx, RegisterUserInput{Email: email, DisplayName: "Teammate", Password: testPassword})
	if err != nil {
		t.Fatalf("RegisterUser: %v", err)
	}
	return s.mustPrincipalFor(t, user.ID)
}

func TestIntegrationInviteLinkLifecycle(t *testing.T) {
	s := newStack(t)
	ownerEmail := unique(t, "owner") + "@example.com"
	agg := s.createOrg(t, ownerEmail)
	orgID := agg.Organization.ID
	owner := s.principalFor(t, ownerEmail)

	issued, err := s.svc.CreateInviteLink(s.ctx, owner, orgID, RoleAgent, "  Front desk  ")
	if err != nil {
		t.Fatalf("CreateInviteLink: %v", err)
	}
	if issued.Token == "" || issued.Note != "Front desk" || issued.Role != RoleAgent {
		t.Fatalf("issued link = %+v, want a token, trimmed note and agent role", issued)
	}

	open, err := s.svc.ListOpenInviteLinks(s.ctx, owner, orgID)
	if err != nil || len(open) != 1 || open[0].ID != issued.ID {
		t.Fatalf("ListOpenInviteLinks = %+v (%v), want the issued link", open, err)
	}

	preview, err := s.svc.PreviewInviteLink(s.ctx, issued.Token)
	if err != nil || preview.OrganizationName != agg.Organization.Name || preview.Role != RoleAgent {
		t.Fatalf("PreviewInviteLink = %+v (%v), want workspace name and agent role", preview, err)
	}

	teammate := s.registerUser(t, "teammate")
	if len(teammate.OrgIDs()) != 0 {
		t.Fatalf("a registered user without a link has scope: %v", teammate.OrgIDs())
	}
	membership, err := s.svc.AcceptInviteLink(s.ctx, teammate, issued.Token)
	if err != nil {
		t.Fatalf("AcceptInviteLink: %v", err)
	}
	if membership.Role != RoleAgent || !membership.IsActive() {
		t.Fatalf("membership = %+v, want active agent", membership)
	}
	teammate = s.mustPrincipalFor(t, teammate.UserID)
	if !teammate.Can(orgID, ActionInboxReply) || teammate.Can(orgID, ActionChannelManage) {
		t.Fatal("accepted agent does not have exactly agent permissions")
	}

	workspaces, err := s.svc.Workspaces(s.ctx, teammate)
	if err != nil || len(workspaces) != 1 || workspaces[0].Organization.ID != orgID || workspaces[0].Role != RoleAgent {
		t.Fatalf("Workspaces = %+v (%v), want the joined workspace as agent", workspaces, err)
	}

	// Single use: a second person cannot reuse the link.
	other := s.registerUser(t, "other")
	if _, err := s.svc.AcceptInviteLink(s.ctx, other, issued.Token); !errors.Is(err, ErrInviteLinkUnusable) {
		t.Fatalf("second accept err = %v, want ErrInviteLinkUnusable", err)
	}
	if _, err := s.svc.PreviewInviteLink(s.ctx, issued.Token); !errors.Is(err, ErrInviteLinkUnusable) {
		t.Fatalf("preview after accept err = %v, want ErrInviteLinkUnusable", err)
	}
	if open, _ := s.svc.ListOpenInviteLinks(s.ctx, owner, orgID); len(open) != 0 {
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

	adminLink, err := s.svc.CreateInviteLink(s.ctx, owner, agg.Organization.ID, RoleAdmin, "")
	if err != nil {
		t.Fatalf("CreateInviteLink: %v", err)
	}
	admin := s.registerUser(t, "admin")
	if _, err := s.svc.AcceptInviteLink(s.ctx, admin, adminLink.Token); err != nil {
		t.Fatalf("AcceptInviteLink: %v", err)
	}
	admin = s.mustPrincipalFor(t, admin.UserID)

	if _, err := s.svc.CreateInviteLink(s.ctx, admin, agg.Organization.ID, RoleAgent, ""); !errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("admin CreateInviteLink err = %v, want ErrPermissionDenied", err)
	}
	if _, err := s.svc.ListOpenInviteLinks(s.ctx, admin, agg.Organization.ID); !errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("admin ListOpenInviteLinks err = %v, want ErrPermissionDenied", err)
	}

	otherOwnerEmail := unique(t, "other-owner") + "@example.com"
	s.createOrg(t, otherOwnerEmail)
	otherOwner := s.principalFor(t, otherOwnerEmail)
	if _, err := s.svc.CreateInviteLink(s.ctx, otherOwner, agg.Organization.ID, RoleAgent, ""); !errors.Is(err, ErrNotMember) {
		t.Fatalf("cross-tenant CreateInviteLink err = %v, want ErrNotMember", err)
	}
	if err := s.svc.RevokeInviteLink(s.ctx, otherOwner, agg.Organization.ID, adminLink.ID); !errors.Is(err, ErrNotMember) {
		t.Fatalf("cross-tenant RevokeInviteLink err = %v, want ErrNotMember", err)
	}
}

func TestIntegrationInviteLinkRevokedAndExpired(t *testing.T) {
	s := newStack(t)
	ownerEmail := unique(t, "owner") + "@example.com"
	agg := s.createOrg(t, ownerEmail)
	orgID := agg.Organization.ID
	owner := s.principalFor(t, ownerEmail)
	teammate := s.registerUser(t, "teammate")

	revoked, err := s.svc.CreateInviteLink(s.ctx, owner, orgID, RoleAgent, "")
	if err != nil {
		t.Fatalf("CreateInviteLink: %v", err)
	}
	if err := s.svc.RevokeInviteLink(s.ctx, owner, orgID, revoked.ID); err != nil {
		t.Fatalf("RevokeInviteLink: %v", err)
	}
	if _, err := s.svc.AcceptInviteLink(s.ctx, teammate, revoked.Token); !errors.Is(err, ErrInviteLinkUnusable) {
		t.Fatalf("accept revoked err = %v, want ErrInviteLinkUnusable", err)
	}
	if err := s.svc.RevokeInviteLink(s.ctx, owner, orgID, revoked.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("revoke twice err = %v, want ErrNotFound", err)
	}

	expiring, err := s.svc.CreateInviteLink(s.ctx, owner, orgID, RoleAgent, "")
	if err != nil {
		t.Fatalf("CreateInviteLink: %v", err)
	}
	later, err := NewService(s.repo, s.f.Pool, s.f.DB, clock.NewFake(time.Now().Add(InviteLinkTTL+time.Hour)), nil, DefaultSessionPolicy())
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	if _, err := later.AcceptInviteLink(s.ctx, teammate, expiring.Token); !errors.Is(err, ErrInviteLinkUnusable) {
		t.Fatalf("accept expired err = %v, want ErrInviteLinkUnusable", err)
	}
	if _, err := s.svc.AcceptInviteLink(s.ctx, teammate, "not-a-real-token"); !errors.Is(err, ErrInviteLinkUnusable) {
		t.Fatalf("accept unknown token err = %v, want ErrInviteLinkUnusable", err)
	}
}

func TestIntegrationInviteLinkExistingMember(t *testing.T) {
	s := newStack(t)
	ownerEmail := unique(t, "owner") + "@example.com"
	agg := s.createOrg(t, ownerEmail)
	orgID := agg.Organization.ID
	owner := s.principalFor(t, ownerEmail)

	link, err := s.svc.CreateInviteLink(s.ctx, owner, orgID, RoleAdmin, "")
	if err != nil {
		t.Fatalf("CreateInviteLink: %v", err)
	}
	// The owner is already active: accepting must not demote them or consume the link.
	if _, err := s.svc.AcceptInviteLink(s.ctx, owner, link.Token); !errors.Is(err, ErrAlreadyMember) {
		t.Fatalf("owner accept err = %v, want ErrAlreadyMember", err)
	}
	current, err := s.repo.GetMembership(s.ctx, s.pool, orgID, owner.UserID)
	if err != nil || current.Role != RoleOwner {
		t.Fatalf("owner membership = %+v (%v), want unchanged owner", current, err)
	}
	if _, err := s.svc.PreviewInviteLink(s.ctx, link.Token); err != nil {
		t.Fatalf("link consumed by an existing member: %v", err)
	}

	// A revoked member can be brought back with a new link, with the link's role.
	former := s.registerUser(t, "former")
	agentLink, err := s.svc.CreateInviteLink(s.ctx, owner, orgID, RoleAgent, "")
	if err != nil {
		t.Fatalf("CreateInviteLink: %v", err)
	}
	if _, err := s.svc.AcceptInviteLink(s.ctx, former, agentLink.Token); err != nil {
		t.Fatalf("AcceptInviteLink: %v", err)
	}
	if _, err := s.svc.RevokeMembership(s.ctx, owner, orgID, former.UserID); err != nil {
		t.Fatalf("RevokeMembership: %v", err)
	}
	reinstated, err := s.svc.AcceptInviteLink(s.ctx, former, link.Token)
	if err != nil {
		t.Fatalf("reinstate with admin link: %v", err)
	}
	if reinstated.Role != RoleAdmin || !reinstated.IsActive() {
		t.Fatalf("reinstated membership = %+v, want active admin", reinstated)
	}
}
