package accounts

import (
	"context"
	"fmt"

	"github.com/zyphrlabs/inquiry-agent/internal/identity"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

// (org, user) pair reports ErrAlreadyMember.
func (r *Repository) CreateMembership(ctx context.Context, q db.Querier, m Membership) (Membership, error) {
	if m.ID == "" {
		m.ID = ids.New()
	}
	if m.Role == "" {
		m.Role = identity.RoleAgent
	}
	if !m.Role.Valid() {
		return Membership{}, fmt.Errorf("accounts: create membership role %q: %w", m.Role, identity.ErrInvalidRole)
	}
	if m.Status == "" {
		m.Status = MembershipInvited
	}
	if !m.Status.Valid() {
		return Membership{}, fmt.Errorf("identity: create membership status %q: %w", m.Status, ErrInvalidInput)
	}
	out, err := scanMembership(q.QueryRow(ctx, `
		INSERT INTO organization_memberships (id, org_id, user_id, role, status, invited_by)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5, NULLIF($6, '')::uuid)
		RETURNING `+membershipColumns,
		m.ID, m.OrgID, m.UserID, string(m.Role), string(m.Status), m.InvitedBy))
	if err != nil {
		return Membership{}, failure("create membership", err)
	}
	return out, nil
}

// GetMembership reads one person's place in one tenant. A user who is a member of
// organization A and asks about organization B gets ErrNotMember: the query is
// scoped, so B's rows are not even examined.
func (r *Repository) GetMembership(ctx context.Context, q db.Querier, orgID, userID string) (Membership, error) {
	out, err := scanMembership(q.QueryRow(ctx, `
		SELECT `+membershipColumns+`
		FROM organization_memberships
		WHERE org_id = $1::uuid AND user_id = $2::uuid`, orgID, userID))
	if err != nil {
		return Membership{}, scanFailure("get membership", err, ErrNotMember)
	}
	return out, nil
}

// ListMemberships returns a tenant's memberships, newest first.
func (r *Repository) ListMemberships(ctx context.Context, q db.Querier, orgID string) ([]Membership, error) {
	rows, err := q.Query(ctx, `
		SELECT `+membershipColumns+`
		FROM organization_memberships
		WHERE org_id = $1::uuid
		ORDER BY role, created_at`, orgID)
	if err != nil {
		return nil, failure("list memberships", err)
	}
	defer rows.Close()

	var out []Membership
	for rows.Next() {
		m, err := scanMembership(rows)
		if err != nil {
			return nil, failure("list memberships", err)
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, failure("list memberships", err)
	}
	return out, nil
}

// ListActiveMemberProfiles returns the active user profiles shown in a tenant's
// roster, ordered for display. Both membership and user status are enforced in
// the query so revoked or disabled profiles cannot appear as active members.
func (r *Repository) ListActiveMemberProfiles(ctx context.Context, q db.Querier, orgID string) ([]MemberProfile, error) {
	rows, err := q.Query(ctx, `SELECT u.id::text,u.display_name,u.email::text,m.role FROM organization_memberships m JOIN users u ON u.id=m.user_id WHERE m.org_id=$1::uuid AND m.status='active' AND u.status='active' ORDER BY lower(u.display_name),u.email`, orgID)
	if err != nil {
		return nil, failure("list active member profiles", err)
	}
	defer rows.Close()
	var out []MemberProfile
	for rows.Next() {
		var member MemberProfile
		var role string
		if err := rows.Scan(&member.ID, &member.DisplayName, &member.Email, &role); err != nil {
			return nil, failure("scan active member profile", err)
		}
		member.Role, err = identity.ParseRole(role)
		if err != nil {
			return nil, failure("decode active member role", err)
		}
		out = append(out, member)
	}
	if err := rows.Err(); err != nil {
		return nil, failure("read active member profiles", err)
	}
	return out, nil
}

// ListMembershipsForUser returns every tenant one person belongs to.
//
// This is the module's one deliberate cross-tenant read, and it is the reason a
// Principal can be built at all: it answers "which organizations may this user
// act inside", so the org ids it produces are the only ones a caller may
// downstream. It is not a way to read another tenant's membership graph — the
// rows it returns are keyed by the requesting user, and every other membership
// method still demands an orgID.
func (r *Repository) ListMembershipsForUser(ctx context.Context, q db.Querier, userID string) ([]Membership, error) {
	rows, err := q.Query(ctx, `
		SELECT `+membershipColumns+`
		FROM organization_memberships
		WHERE user_id = $1::uuid
		ORDER BY created_at`, userID)
	if err != nil {
		return nil, failure("list memberships for user", err)
	}
	defer rows.Close()

	var out []Membership
	for rows.Next() {
		m, err := scanMembership(rows)
		if err != nil {
			return nil, failure("list memberships for user", err)
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, failure("list memberships for user", err)
	}
	return out, nil
}

// LockOwnerMemberships selects the tenant's owner memberships with FOR UPDATE.
//
// The lock is the last-owner guard's whole basis: two concurrent demotions
// serialize here instead of racing on a count, so the second transaction re-reads
// the owner set after the first has committed and sees that it would leave the
// organization ownerless. Read Committed re-evaluates the predicate on wake, which
// is why a demoted row drops out of the result rather than being counted twice.
func (r *Repository) LockOwnerMemberships(ctx context.Context, q db.Querier, orgID string) ([]Membership, error) {
	rows, err := q.Query(ctx, `
		SELECT `+membershipColumns+`
		FROM organization_memberships
		WHERE org_id = $1::uuid AND role = 'owner'
		ORDER BY id
		FOR UPDATE`, orgID)
	if err != nil {
		return nil, failure("lock owner memberships", err)
	}
	defer rows.Close()

	var out []Membership
	for rows.Next() {
		m, err := scanMembership(rows)
		if err != nil {
			return nil, failure("lock owner memberships", err)
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, failure("lock owner memberships", err)
	}
	return out, nil
}

// UpdateMembershipRole changes what a person may do inside one tenant.
func (r *Repository) UpdateMembershipRole(ctx context.Context, q db.Querier, orgID, userID string, role identity.Role) (Membership, error) {
	if !role.Valid() {
		return Membership{}, fmt.Errorf("accounts: update membership role %q: %w", role, identity.ErrInvalidRole)
	}
	out, err := scanMembership(q.QueryRow(ctx, `
		UPDATE organization_memberships
		SET role = $3
		WHERE org_id = $1::uuid AND user_id = $2::uuid
		RETURNING `+membershipColumns, orgID, userID, string(role)))
	if err != nil {
		return Membership{}, scanFailure("update membership role", err, ErrNotMember)
	}
	return out, nil
}

// UpdateMembershipStatus moves a membership between invited, active and revoked.
func (r *Repository) UpdateMembershipStatus(ctx context.Context, q db.Querier, orgID, userID string, status MembershipStatus) (Membership, error) {
	if !status.Valid() {
		return Membership{}, fmt.Errorf("identity: update membership status %q: %w", status, ErrInvalidInput)
	}
	out, err := scanMembership(q.QueryRow(ctx, `
		UPDATE organization_memberships
		SET status = $3
		WHERE org_id = $1::uuid AND user_id = $2::uuid
		RETURNING `+membershipColumns, orgID, userID, string(status)))
	if err != nil {
		return Membership{}, scanFailure("update membership status", err, ErrNotMember)
	}
	return out, nil
}

// Audit events.
//
// audit_events is append-only and a database trigger rejects UPDATE and DELETE.
// This repository therefore offers no mutation or removal for it, and a caller
// who wants to "correct" an audit record is asking for a second event that
// explains the first.

// AppendAudit writes one event. It takes the Querier so a service can commit its
// decision and its evidence together: an audit row that can be lost while the

func scanMembership(row rowScanner) (Membership, error) {
	var (
		m            Membership
		role, status string
	)
	if err := row.Scan(&m.ID, &m.OrgID, &m.UserID, &role, &status,
		&m.InvitedBy, &m.CreatedAt, &m.UpdatedAt); err != nil {
		return Membership{}, err
	}
	// A role or status the Go types do not know about means the schema and this
	// module have diverged. Fail loudly rather than minting a Membership with a
	// zero role, which authorizes nothing and looks like a permissions bug.
	parsed, err := identity.ParseRole(role)
	if err != nil {
		return Membership{}, err
	}
	m.Role = parsed
	if !MembershipStatus(status).Valid() {
		return Membership{}, fmt.Errorf("identity: membership status %q: %w", status, ErrInvalidInput)
	}
	m.Status = MembershipStatus(status)
	return m, nil
}
