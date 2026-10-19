package accounts

import (
	"context"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

// LockUserForAccount is the first lock in account provisioning and selection.
// Callers must not inspect a user's default mapping or memberships until this
// row lock is held, so concurrent browser tabs cannot create separate defaults.
func (r *Repository) LockUserForAccount(ctx context.Context, q db.Querier, userID string) (User, error) {
	user, err := scanUser(q.QueryRow(ctx, `
		SELECT `+userColumns+`
		FROM users
		WHERE id = $1::uuid
		FOR UPDATE`, userID))
	if err != nil {
		return User{}, scanFailure("lock user for account", err, ErrNotFound)
	}
	return user, nil
}

func (r *Repository) DefaultAccountOrg(ctx context.Context, q db.Querier, userID string) (string, error) {
	var orgID string
	err := q.QueryRow(ctx, `SELECT org_id::text FROM user_accounts WHERE user_id = $1::uuid`, userID).Scan(&orgID)
	if err != nil {
		return "", scanFailure("read default account", err, ErrNotFound)
	}
	return orgID, nil
}

// LockUserMembership re-reads the mapped membership after the user lock and
// holds it while the caller validates the account. Status is intentionally not
// filtered from the query: a revoked mapping must fail closed, never fall back.
func (r *Repository) LockUserMembership(ctx context.Context, q db.Querier, userID, orgID string) (Membership, error) {
	const columns = `m.id::text, m.org_id::text, m.user_id::text, m.role, m.status,
		COALESCE(m.invited_by::text, ''), m.created_at, m.updated_at`
	m, err := scanMembership(q.QueryRow(ctx, `
		SELECT `+columns+`
		FROM organization_memberships m
		WHERE m.user_id = $1::uuid AND m.org_id = $2::uuid
		FOR UPDATE OF m`, userID, orgID))
	if err != nil {
		return Membership{}, scanFailure("lock account membership", err, ErrNotMember)
	}
	return m, nil
}

// LockPreferredAccountMembership chooses the canonical default from eligible
// memberships and locks both membership and organization before returning it.
// Owner access wins, then the oldest membership, then its immutable id.
func (r *Repository) LockPreferredAccountMembership(ctx context.Context, q db.Querier, userID string) (Membership, Organization, error) {
	const columns = `m.id::text, m.org_id::text, m.user_id::text, m.role, m.status,
		COALESCE(m.invited_by::text, ''), m.created_at, m.updated_at`
	m, err := scanMembership(q.QueryRow(ctx, `
		SELECT `+columns+`
		FROM organization_memberships m
		JOIN organizations o ON o.id = m.org_id
		WHERE m.user_id = $1::uuid AND m.status = 'active' AND o.status IN ('draft', 'active')
		ORDER BY CASE WHEN m.role = 'owner' THEN 0 ELSE 1 END, m.created_at, m.id
		LIMIT 1
		FOR UPDATE OF m, o`, userID))
	if err != nil {
		return Membership{}, Organization{}, scanFailure("lock preferred account membership", err, ErrNotFound)
	}
	org, err := r.LockOrganization(ctx, q, m.OrgID)
	if err != nil {
		return Membership{}, Organization{}, err
	}
	return m, org, nil
}

// AccountHistoryState reports whether an unmapped user has old memberships that
// should block account creation. This prevents a revoked or suspended identity
// from obtaining a fresh account merely because its default mapping is absent.
func (r *Repository) AccountHistoryState(ctx context.Context, q db.Querier, userID string) (hasMembership, suspended bool, err error) {
	err = q.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM organization_memberships WHERE user_id = $1::uuid
		), EXISTS (
			SELECT 1 FROM organization_memberships m
			JOIN organizations o ON o.id = m.org_id
			WHERE m.user_id = $1::uuid AND o.status IN ('suspended', 'archived')
		)`, userID).Scan(&hasMembership, &suspended)
	if err != nil {
		return false, false, failure("read account history", err)
	}
	return hasMembership, suspended, nil
}

func (r *Repository) InsertUserAccount(ctx context.Context, q db.Querier, userID, orgID string) error {
	_, err := q.Exec(ctx, `INSERT INTO user_accounts (user_id, org_id) VALUES ($1::uuid, $2::uuid)`, userID, orgID)
	if err != nil {
		return failure("persist default account", err)
	}
	return nil
}

func (r *Repository) SetUserAccount(ctx context.Context, q db.Querier, userID, orgID string) error {
	_, err := q.Exec(ctx, `
		INSERT INTO user_accounts (user_id, org_id) VALUES ($1::uuid, $2::uuid)
		ON CONFLICT (user_id) DO UPDATE SET org_id = EXCLUDED.org_id`, userID, orgID)
	if err != nil {
		return failure("select account", err)
	}
	return nil
}

func (r *Repository) LockOrganization(ctx context.Context, q db.Querier, orgID string) (Organization, error) {
	org, err := scanOrganization(q.QueryRow(ctx, `
		SELECT `+organizationColumns+`
		FROM organizations
		WHERE id = $1::uuid
		FOR UPDATE`, orgID))
	if err != nil {
		return Organization{}, scanFailure("lock account organization", err, ErrNotFound)
	}
	return org, nil
}
