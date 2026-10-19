//go:build integration

package accounts

import (
	"context"
	"errors"

	"github.com/zyphrlabs/inquiry-agent/internal/identity"
	"github.com/zyphrlabs/inquiry-agent/internal/invites"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

type testInviteAccountAccess struct{ repo *Repository }

func (a testInviteAccountAccess) LockUser(ctx context.Context, q db.Querier, id string) (invites.User, error) {
	u, err := a.repo.LockUserForAccount(ctx, q, id)
	return invites.User{ID: u.ID, Disabled: u.IsDisabled()}, inviteTestError(err)
}
func (a testInviteAccountAccess) LockMembership(ctx context.Context, q db.Querier, user, org string) (invites.Membership, error) {
	m, err := a.repo.LockUserMembership(ctx, q, user, org)
	return testInviteMembership(m), inviteTestError(err)
}
func (a testInviteAccountAccess) LockOrganization(ctx context.Context, q db.Querier, id string) (invites.Organization, error) {
	o, err := a.repo.LockOrganization(ctx, q, id)
	return invites.Organization{ID: o.ID, Name: o.Name, Selectable: o.Status == OrgStatusDraft || o.Status == OrgStatusActive}, inviteTestError(err)
}
func (a testInviteAccountAccess) DefaultAccount(ctx context.Context, q db.Querier, user string) (string, error) {
	id, err := a.repo.DefaultAccountOrg(ctx, q, user)
	return id, inviteTestError(err)
}
func (a testInviteAccountAccess) SetAccount(ctx context.Context, q db.Querier, user, org string) error {
	return inviteTestError(a.repo.SetUserAccount(ctx, q, user, org))
}
func (a testInviteAccountAccess) LockOwners(ctx context.Context, q db.Querier, org string) ([]invites.Membership, error) {
	owners, err := a.repo.LockOwnerMemberships(ctx, q, org)
	out := make([]invites.Membership, 0, len(owners))
	for _, owner := range owners {
		out = append(out, testInviteMembership(owner))
	}
	return out, inviteTestError(err)
}
func (a testInviteAccountAccess) GetMembership(ctx context.Context, q db.Querier, org, user string) (invites.Membership, error) {
	m, err := a.repo.GetMembership(ctx, q, org, user)
	return testInviteMembership(m), inviteTestError(err)
}
func (a testInviteAccountAccess) CreateMembership(ctx context.Context, q db.Querier, m invites.Membership) (invites.Membership, error) {
	created, err := a.repo.CreateMembership(ctx, q, Membership{OrgID: m.OrgID, UserID: m.UserID, Role: m.Role, Status: testInviteMembershipStatus(m.Active), InvitedBy: m.InvitedBy})
	return testInviteMembership(created), inviteTestError(err)
}
func (a testInviteAccountAccess) UpdateMembershipRole(ctx context.Context, q db.Querier, org, user string, role identity.Role) (invites.Membership, error) {
	m, err := a.repo.UpdateMembershipRole(ctx, q, org, user, role)
	return testInviteMembership(m), inviteTestError(err)
}
func (a testInviteAccountAccess) UpdateMembershipStatus(ctx context.Context, q db.Querier, org, user string, active bool) (invites.Membership, error) {
	m, err := a.repo.UpdateMembershipStatus(ctx, q, org, user, testInviteMembershipStatus(active))
	return testInviteMembership(m), inviteTestError(err)
}
func (a testInviteAccountAccess) GetOrganization(ctx context.Context, q db.Querier, id string) (invites.Organization, error) {
	o, err := a.repo.GetOrganization(ctx, q, id)
	return invites.Organization{ID: o.ID, Name: o.Name, Selectable: o.Status == OrgStatusDraft || o.Status == OrgStatusActive}, inviteTestError(err)
}
func (a testInviteAccountAccess) AppendAudit(ctx context.Context, q db.Querier, e invites.AuditRecord) error {
	_, err := a.repo.AppendAudit(ctx, q, AuditEvent{OrgID: e.OrgID, ActorType: ActorUser, ActorID: e.ActorID, Action: e.Action,
		TargetType: e.TargetType, TargetID: e.TargetID, Outcome: AuditSucceeded, Reason: e.Reason,
		CorrelationID: e.CorrelationID, RequestID: e.RequestID, Metadata: AuditMetadata{Role: e.Metadata.Role, UserID: e.Metadata.UserID}, CreatedAt: e.CreatedAt})
	return inviteTestError(err)
}
func testInviteMembership(m Membership) invites.Membership {
	return invites.Membership{ID: m.ID, OrgID: m.OrgID, UserID: m.UserID, InvitedBy: m.InvitedBy, Role: m.Role, Active: m.IsActive()}
}
func testInviteMembershipStatus(active bool) MembershipStatus {
	if active {
		return MembershipActive
	}
	return MembershipRevoked
}
func inviteTestError(err error) error {
	switch {
	case errors.Is(err, ErrNotFound):
		return invites.ErrNotFound
	case errors.Is(err, ErrNotMember):
		return invites.ErrNotMember
	case errors.Is(err, ErrAlreadyMember):
		return invites.ErrAlreadyMember
	case errors.Is(err, ErrOrgInactive):
		return invites.ErrOrgInactive
	case errors.Is(err, identity.ErrUserDisabled):
		return invites.ErrUserDisabled
	default:
		return err
	}
}
