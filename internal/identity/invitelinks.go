package identity

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

// HashToken stores invite tokens as a one-way digest.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// Invite links let an owner bring a teammate into a workspace without email
// delivery. The link's token is the credential: it is shown once, stored only
// as a digest, expires, and is consumed by the first acceptance.
const (
	// InviteLinkTTL is how long an invite link can be accepted.
	InviteLinkTTL = 7 * 24 * time.Hour
	// MaxInviteLinkNote mirrors workspace_invitations.note's length check.
	MaxInviteLinkNote = 200
	inviteTokenBytes  = 32
)

// ErrInviteLinkUnusable reports a link that is unknown, expired, revoked or
// already accepted. The cases are deliberately indistinguishable to callers
// holding only the token.
var ErrInviteLinkUnusable = errors.New("identity: invite link is invalid or no longer usable")

// InviteLink is one invitation. It never carries the token.
type InviteLink struct {
	ID         string
	OrgID      string
	Role       Role
	Note       string
	CreatedBy  string
	CreatedAt  time.Time
	ExpiresAt  time.Time
	AcceptedBy string
	AcceptedAt *time.Time
	RevokedAt  *time.Time
}

// UsableAt reports whether the link can still be accepted.
func (l InviteLink) UsableAt(now time.Time) bool {
	return l.AcceptedAt == nil && l.RevokedAt == nil && now.Before(l.ExpiresAt)
}

// IssuedInviteLink is returned once, at creation, with the bearer token.
type IssuedInviteLink struct {
	InviteLink
	Token string
}

// InviteLinkPreview is what a token holder may learn before accepting.
type InviteLinkPreview struct {
	OrganizationID   string
	OrganizationName string
	Role             Role
	ExpiresAt        time.Time
}

// CreateInviteLink issues a link that grants role in orgID to whoever accepts it.
func (s *Service) CreateInviteLink(ctx context.Context, p Principal, orgID string, role Role, note string) (IssuedInviteLink, error) {
	if err := s.Authorize(ctx, p, orgID, ActionOrgManage); err != nil {
		return IssuedInviteLink{}, err
	}
	if !role.Valid() {
		return IssuedInviteLink{}, fmt.Errorf("identity: invite link role %q: %w", role, ErrInvalidRole)
	}
	note = strings.TrimSpace(note)
	if utf8.RuneCountInString(note) > MaxInviteLinkNote {
		return IssuedInviteLink{}, fmt.Errorf("identity: invite link note longer than %d characters: %w", MaxInviteLinkNote, ErrInvalidInput)
	}
	token, err := ids.RandomToken(inviteTokenBytes)
	if err != nil {
		return IssuedInviteLink{}, fmt.Errorf("identity: mint invite token: %w", err)
	}
	now := s.clk.Now()
	link := InviteLink{
		ID:        ids.New(),
		OrgID:     orgID,
		Role:      role,
		Note:      note,
		CreatedBy: p.UserID,
		CreatedAt: now,
		ExpiresAt: now.Add(InviteLinkTTL),
	}

	err = s.transactions.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		created, err := s.repo.CreateInviteLink(ctx, tx, link, HashToken(token))
		if err != nil {
			return err
		}
		link = created
		_, err = s.repo.AppendAudit(ctx, tx, s.event(ctx, p.Actor(), orgID,
			"invitation.created", "workspace_invitation", link.ID, AuditSucceeded,
			fmt.Sprintf("invite link for role %s created by role %s", role, p.Memberships[orgID]),
			AuditMetadata{Role: string(role)}))
		return err
	})
	if err != nil {
		return IssuedInviteLink{}, err
	}
	return IssuedInviteLink{InviteLink: link, Token: token}, nil
}

// ListOpenInviteLinks returns the tenant's links that can still be accepted.
func (s *Service) ListOpenInviteLinks(ctx context.Context, p Principal, orgID string) ([]InviteLink, error) {
	if err := s.Authorize(ctx, p, orgID, ActionOrgManage); err != nil {
		return nil, err
	}
	return s.repo.ListOpenInviteLinks(ctx, s.queries, orgID, s.clk.Now())
}

// RevokeInviteLink stops a link from being accepted.
func (s *Service) RevokeInviteLink(ctx context.Context, p Principal, orgID, linkID string) error {
	if err := s.Authorize(ctx, p, orgID, ActionOrgManage); err != nil {
		return err
	}
	return s.transactions.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		if err := s.repo.RevokeInviteLink(ctx, tx, orgID, linkID, s.clk.Now()); err != nil {
			return err
		}
		_, err := s.repo.AppendAudit(ctx, tx, s.event(ctx, p.Actor(), orgID,
			"invitation.revoked", "workspace_invitation", linkID, AuditSucceeded,
			fmt.Sprintf("invite link revoked by role %s", p.Memberships[orgID]), AuditMetadata{}))
		return err
	})
}

// PreviewInviteLink tells a token holder which workspace and role the link grants.
func (s *Service) PreviewInviteLink(ctx context.Context, token string) (InviteLinkPreview, error) {
	link, err := s.repo.GetInviteLinkByTokenHash(ctx, s.queries, HashToken(token))
	if err != nil {
		return InviteLinkPreview{}, inviteLinkFailure(err)
	}
	if !link.UsableAt(s.clk.Now()) {
		return InviteLinkPreview{}, ErrInviteLinkUnusable
	}
	org, err := s.repo.GetOrganization(ctx, s.queries, link.OrgID)
	if err != nil {
		return InviteLinkPreview{}, err
	}
	return InviteLinkPreview{OrganizationID: org.ID, OrganizationName: org.Name, Role: link.Role, ExpiresAt: link.ExpiresAt}, nil
}

// AcceptInviteLink makes the principal an active member of the link's
// workspace with the link's role, and consumes the link. A person who is
// already an active member keeps their membership and the link stays usable.
func (s *Service) AcceptInviteLink(ctx context.Context, p Principal, token string) (Membership, error) {
	if p.UserID == "" {
		return Membership{}, fmt.Errorf("identity: accept invite link without a user: %w", ErrInvalidInput)
	}
	var out Membership
	err := s.transactions.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		user, err := s.repo.LockUserForAccount(ctx, tx, p.UserID)
		if err != nil {
			return err
		}
		if user.IsDisabled() {
			return ErrUserDisabled
		}
		link, err := s.repo.LockInviteLinkByTokenHash(ctx, tx, HashToken(token))
		if err != nil {
			return inviteLinkFailure(err)
		}
		now := s.clk.Now()
		if link.AcceptedAt != nil {
			if link.AcceptedBy != user.ID || link.RevokedAt != nil {
				return ErrInviteLinkUnusable
			}
			// The first acceptance and account selection committed together. A
			// retry can recover that result, but it must never grant or restore
			// membership after access was revoked.
			membership, err := s.repo.LockUserMembership(ctx, tx, user.ID, link.OrgID)
			if err != nil {
				return err
			}
			if !membership.IsActive() {
				return ErrNotMember
			}
			account, err := s.repo.LockOrganization(ctx, tx, link.OrgID)
			if err != nil {
				return err
			}
			if !selectableAccountStatus(account.Status) {
				return ErrOrgInactive
			}
			currentOrgID, err := s.repo.DefaultAccountOrg(ctx, tx, user.ID)
			switch {
			case errors.Is(err, ErrNotFound):
				if err := s.repo.SetUserAccount(ctx, tx, user.ID, link.OrgID); err != nil {
					return err
				}
			case err != nil:
				return err
			case currentOrgID != link.OrgID:
				// A later explicit account switch wins over a delayed retry of
				// the old invite request. Validate that current mapping, then
				// leave it in place.
				if _, _, err := s.lockAccount(ctx, tx, user.ID, currentOrgID); err != nil {
					return err
				}
			}
			out = membership
			return nil
		}
		if link.RevokedAt != nil || !now.Before(link.ExpiresAt) {
			return ErrInviteLinkUnusable
		}
		if _, err := s.repo.LockOwnerMemberships(ctx, tx, link.OrgID); err != nil {
			return err
		}
		membership, err := s.grantInvitedMembership(ctx, tx, link, p.UserID)
		if err != nil {
			return err
		}
		account, err := s.repo.LockOrganization(ctx, tx, link.OrgID)
		if err != nil {
			return err
		}
		if !selectableAccountStatus(account.Status) {
			return ErrOrgInactive
		}
		// Accepting the invite is the user's explicit choice to enter this
		// account. Persist that choice with the membership and invite consumption.
		if err := s.repo.SetUserAccount(ctx, tx, user.ID, link.OrgID); err != nil {
			return err
		}
		if err := s.repo.MarkInviteLinkAccepted(ctx, tx, link.ID, p.UserID, now); err != nil {
			return err
		}
		if _, err := s.repo.AppendAudit(ctx, tx, s.event(ctx, p.Actor(), link.OrgID,
			"invitation.accepted", "workspace_invitation", link.ID, AuditSucceeded,
			fmt.Sprintf("invite link accepted; access granted as %s", link.Role),
			AuditMetadata{UserID: p.UserID, Role: string(link.Role)})); err != nil {
			return err
		}
		out = membership
		return nil
	})
	if err != nil {
		return Membership{}, err
	}
	return out, nil
}

// grantInvitedMembership creates or reinstates the membership a link grants.
func (s *Service) grantInvitedMembership(ctx context.Context, tx db.Querier, link InviteLink, userID string) (Membership, error) {
	existing, err := s.repo.GetMembership(ctx, tx, link.OrgID, userID)
	switch {
	case errors.Is(err, ErrNotMember):
		return s.repo.CreateMembership(ctx, tx, Membership{
			OrgID: link.OrgID, UserID: userID, Role: link.Role, Status: MembershipActive, InvitedBy: link.CreatedBy,
		})
	case err != nil:
		return Membership{}, err
	case existing.IsActive():
		return Membership{}, fmt.Errorf("identity: accept invite link in organization %s: %w", link.OrgID, ErrAlreadyMember)
	}
	if _, err := s.repo.UpdateMembershipRole(ctx, tx, link.OrgID, userID, link.Role); err != nil {
		return Membership{}, err
	}
	return s.repo.UpdateMembershipStatus(ctx, tx, link.OrgID, userID, MembershipActive)
}

func inviteLinkFailure(err error) error {
	if errors.Is(err, ErrNotFound) {
		return ErrInviteLinkUnusable
	}
	return err
}
