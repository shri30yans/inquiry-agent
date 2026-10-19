package accounts

import (
	"context"
	"fmt"
	"strings"

	"github.com/zyphrlabs/inquiry-agent/internal/identity"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

// CreateOrganizationInput is a tenant plus the identity that will own it.
type CreateOrganizationInput struct {
	Organization Organization
	Owner        User
}

// OrganizationAggregate is the result of creating a tenant: the rows that must
// exist together for the organization to be usable at all.
type OrganizationAggregate struct {
	Organization Organization
	Owner        User
	Membership   Membership
}

// CreateOrganizationWithOwner writes a tenant, its first user and that user's
// owner membership as one unit, returning the aggregate.
//
// All three are created here rather than in sequence at the call site because a
// partially created tenant is worse than a failed one: an organization with no
// owner can never be activated, and a user with no membership cannot see it. The
// owner role is not a parameter — being the first owner is what makes the
// invariant "an active organization has an owner" true from birth.
//
// When q is the pool the write runs in a transaction this method begins; when q
// is already a transaction it joins the caller's, so a service can commit the
// tenant, the audit row and anything else together.
func (r *Repository) CreateOrganizationWithOwner(ctx context.Context, q db.Querier, in CreateOrganizationInput) (OrganizationAggregate, error) {
	if in.Owner.AuthSubject == "" {
		return OrganizationAggregate{}, fmt.Errorf("identity: create organization: owner subject required: %w", ErrInvalidInput)
	}
	if err := ValidateSlug(in.Organization.Slug); err != nil {
		return OrganizationAggregate{}, err
	}

	var agg OrganizationAggregate
	err := r.atomically(ctx, q, func(ctx context.Context, tx db.Querier) error {
		org, err := r.CreateOrganization(ctx, tx, in.Organization)
		if err != nil {
			return err
		}
		owner, err := r.CreateUser(ctx, tx, in.Owner)
		if err != nil {
			return err
		}
		membership, err := r.CreateMembership(ctx, tx, Membership{
			ID:     ids.New(),
			OrgID:  org.ID,
			UserID: owner.ID,
			Role:   identity.RoleOwner,
			Status: MembershipActive,
		})
		if err != nil {
			return err
		}
		agg = OrganizationAggregate{Organization: org, Owner: owner, Membership: membership}
		return nil
	})
	if err != nil {
		return OrganizationAggregate{}, err
	}
	return agg, nil
}

// CreateOrganization writes one organization row by itself. Any flow that also
// needs an owner and a user must use CreateOrganizationWithOwner: three inserts
// that each succeed on their own are how a tenant ends up with nobody able to
// administer it. A slug already taken reports ErrDuplicateSlug.
func (r *Repository) CreateOrganization(ctx context.Context, q db.Querier, o Organization) (Organization, error) {
	if o.ID == "" {
		o.ID = ids.New()
	}
	status := o.Status
	if status == "" {
		status = OrgStatusDraft
	}
	if !status.Valid() {
		return Organization{}, fmt.Errorf("identity: create organization status %q: %w", status, ErrInvalidInput)
	}
	timezone := o.Timezone
	if timezone == "" {
		timezone = DefaultTimezone
	}

	out, err := scanOrganization(q.QueryRow(ctx, `
		INSERT INTO organizations (id, name, slug, timezone, status)
		VALUES ($1::uuid, $2, $3, $4, $5)
		RETURNING `+organizationColumns,
		o.ID, o.Name, o.Slug, timezone, string(status)))
	if err != nil {
		return Organization{}, failure("create organization", err)
	}
	return out, nil
}

// GetOrganization reads one tenant.
//
// organizations carries no org_id column: it *is* the tenant, and naming the id
// is the whole scope. Every tenant-owned table in this repository still filters
// by orgID.
func (r *Repository) GetOrganization(ctx context.Context, q db.Querier, orgID string) (Organization, error) {
	out, err := scanOrganization(q.QueryRow(ctx, `
		SELECT `+organizationColumns+`
		FROM organizations
		WHERE id = $1::uuid`, orgID))
	if err != nil {
		return Organization{}, scanFailure("get organization", err, ErrNotFound)
	}
	return out, nil
}

// ListOrganizations reads the named tenants, ordered by name. Like
// GetOrganization, the ids are the whole scope; callers pass only ids the
// principal is a member of.
func (r *Repository) ListOrganizations(ctx context.Context, q db.Querier, orgIDs []string) ([]Organization, error) {
	rows, err := q.Query(ctx, `
		SELECT `+organizationColumns+`
		FROM organizations
		WHERE id = ANY($1::uuid[])
		ORDER BY name, id`, orgIDs)
	if err != nil {
		return nil, failure("list organizations", err)
	}
	defer rows.Close()

	var out []Organization
	for rows.Next() {
		o, err := scanOrganization(rows)
		if err != nil {
			return nil, failure("list organizations", err)
		}
		out = append(out, o)
	}
	if err := rows.Err(); err != nil {
		return nil, failure("list organizations", err)
	}
	return out, nil
}

// GetOrganizationBySlug resolves a tenant from its public identifier.
//
// This is deliberately unscoped by org id: discovering the id is the point of the
// lookup, and scoping it would be circular. The slug is not a secret and grants
// nothing on its own — a caller still has to prove membership.
func (r *Repository) GetOrganizationBySlug(ctx context.Context, q db.Querier, slug string) (Organization, error) {
	out, err := scanOrganization(q.QueryRow(ctx, `
		SELECT `+organizationColumns+`
		FROM organizations
		WHERE slug = $1`,
		strings.ToLower(strings.TrimSpace(slug))))
	if err != nil {
		return Organization{}, scanFailure("get organization by slug", err, ErrNotFound)
	}
	return out, nil
}

// UpdateOrganizationStatus moves a tenant between lifecycle stages.
func (r *Repository) UpdateOrganizationStatus(ctx context.Context, q db.Querier, orgID string, status OrgStatus) (Organization, error) {
	if !status.Valid() {
		return Organization{}, fmt.Errorf("identity: update organization status %q: %w", status, ErrInvalidInput)
	}
	out, err := scanOrganization(q.QueryRow(ctx, `
		UPDATE organizations
		SET status = $2
		WHERE id = $1::uuid
		RETURNING `+organizationColumns,
		orgID, string(status)))
	if err != nil {
		return Organization{}, scanFailure("update organization status", err, ErrNotFound)
	}
	return out, nil
}

// Users.

// CreateUser writes an app profile linked to a verified external auth subject.

func scanOrganization(row rowScanner) (Organization, error) {
	var (
		o      Organization
		status string
	)
	if err := row.Scan(&o.ID, &o.Name, &o.Slug, &o.Timezone, &status, &o.CreatedAt, &o.UpdatedAt); err != nil {
		return Organization{}, err
	}
	if !OrgStatus(status).Valid() {
		return Organization{}, fmt.Errorf("identity: organization status %q: %w", status, ErrInvalidInput)
	}
	o.Status = OrgStatus(status)
	return o, nil
}
