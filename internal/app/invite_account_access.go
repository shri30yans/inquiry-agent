package app

import (
	"context"
	"errors"

	"github.com/zyphrlabs/inquiry-agent/internal/accounts"
	"github.com/zyphrlabs/inquiry-agent/internal/identity"
	"github.com/zyphrlabs/inquiry-agent/internal/invites"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

type inviteAccountAccess struct{ repository *accounts.Repository }

func (a inviteAccountAccess) LockUser(ctx context.Context, q db.Querier, userID string) (invites.User, error) {
	user, err := a.repository.LockUserForAccount(ctx, q, userID)
	return invites.User{ID: user.ID, Disabled: user.IsDisabled()}, inviteAccountError(err)
}

func (a inviteAccountAccess) LockMembership(ctx context.Context, q db.Querier, userID, orgID string) (invites.Membership, error) {
	membership, err := a.repository.LockUserMembership(ctx, q, userID, orgID)
	return inviteMembership(membership), inviteAccountError(err)
}

func (a inviteAccountAccess) LockOrganization(ctx context.Context, q db.Querier, orgID string) (invites.Organization, error) {
	org, err := a.repository.LockOrganization(ctx, q, orgID)
	return invites.Organization{ID: org.ID, Name: org.Name, Selectable: org.Status == accounts.OrgStatusDraft || org.Status == accounts.OrgStatusActive}, inviteAccountError(err)
}

func (a inviteAccountAccess) DefaultAccount(ctx context.Context, q db.Querier, userID string) (string, error) {
	orgID, err := a.repository.DefaultAccountOrg(ctx, q, userID)
	return orgID, inviteAccountError(err)
}

func (a inviteAccountAccess) SetAccount(ctx context.Context, q db.Querier, userID, orgID string) error {
	return inviteAccountError(a.repository.SetUserAccount(ctx, q, userID, orgID))
}

func (a inviteAccountAccess) LockOwners(ctx context.Context, q db.Querier, orgID string) ([]invites.Membership, error) {
	members, err := a.repository.LockOwnerMemberships(ctx, q, orgID)
	out := make([]invites.Membership, 0, len(members))
	for _, member := range members {
		out = append(out, inviteMembership(member))
	}
	return out, inviteAccountError(err)
}

func (a inviteAccountAccess) GetMembership(ctx context.Context, q db.Querier, orgID, userID string) (invites.Membership, error) {
	membership, err := a.repository.GetMembership(ctx, q, orgID, userID)
	return inviteMembership(membership), inviteAccountError(err)
}

func (a inviteAccountAccess) CreateMembership(ctx context.Context, q db.Querier, in invites.Membership) (invites.Membership, error) {
	membership, err := a.repository.CreateMembership(ctx, q, accounts.Membership{
		OrgID: in.OrgID, UserID: in.UserID, Role: in.Role, Status: invitedMembershipStatus(in.Active), InvitedBy: in.InvitedBy,
	})
	return inviteMembership(membership), inviteAccountError(err)
}

func (a inviteAccountAccess) UpdateMembershipRole(ctx context.Context, q db.Querier, orgID, userID string, role identity.Role) (invites.Membership, error) {
	membership, err := a.repository.UpdateMembershipRole(ctx, q, orgID, userID, role)
	return inviteMembership(membership), inviteAccountError(err)
}

func (a inviteAccountAccess) UpdateMembershipStatus(ctx context.Context, q db.Querier, orgID, userID string, active bool) (invites.Membership, error) {
	membership, err := a.repository.UpdateMembershipStatus(ctx, q, orgID, userID, invitedMembershipStatus(active))
	return inviteMembership(membership), inviteAccountError(err)
}

func (a inviteAccountAccess) GetOrganization(ctx context.Context, q db.Querier, orgID string) (invites.Organization, error) {
	org, err := a.repository.GetOrganization(ctx, q, orgID)
	return invites.Organization{ID: org.ID, Name: org.Name, Selectable: org.Status == accounts.OrgStatusDraft || org.Status == accounts.OrgStatusActive}, inviteAccountError(err)
}

func (a inviteAccountAccess) AppendAudit(ctx context.Context, q db.Querier, event invites.AuditRecord) error {
	_, err := a.repository.AppendAudit(ctx, q, accounts.AuditEvent{
		OrgID: event.OrgID, ActorType: accounts.ActorUser, ActorID: event.ActorID,
		Action: event.Action, TargetType: event.TargetType, TargetID: event.TargetID,
		Outcome: accounts.AuditSucceeded, Reason: event.Reason,
		CorrelationID: event.CorrelationID, RequestID: event.RequestID,
		Metadata:  accounts.AuditMetadata{Role: event.Metadata.Role, UserID: event.Metadata.UserID},
		CreatedAt: event.CreatedAt,
	})
	return err
}

func inviteMembership(member accounts.Membership) invites.Membership {
	return invites.Membership{ID: member.ID, OrgID: member.OrgID, UserID: member.UserID, InvitedBy: member.InvitedBy,
		Role: member.Role, Active: member.IsActive()}
}

func invitedMembershipStatus(active bool) accounts.MembershipStatus {
	if active {
		return accounts.MembershipActive
	}
	return accounts.MembershipRevoked
}

func inviteAccountError(err error) error {
	switch {
	case errors.Is(err, accounts.ErrNotFound):
		return invites.ErrNotFound
	case errors.Is(err, accounts.ErrNotMember):
		return invites.ErrNotMember
	case errors.Is(err, accounts.ErrAlreadyMember):
		return invites.ErrAlreadyMember
	case errors.Is(err, accounts.ErrOrgInactive):
		return invites.ErrOrgInactive
	case errors.Is(err, identity.ErrUserDisabled):
		return invites.ErrUserDisabled
	default:
		return err
	}
}
