package identity

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

// TransactionRunner begins one database transaction and hands fn the Querier
// that writes inside it. *db.DB satisfies it.
//
// The identity module needs a runner rather than only a Querier because three of
// its operations are genuinely multi-row: a new tenant with its owner, a
// membership change and the audit row that explains it, and the last-owner guard
// that must not be able to interleave with a competing demotion.
type TransactionRunner interface {
	Tx(ctx context.Context, fn func(ctx context.Context, tx db.Querier) error) error
}

// Repository is the SQL layer over organizations, users,
// organization_memberships, auth_sessions and audit_events.
//
// It owns no business rule and holds no connection: every method takes a
// db.Querier, so a caller chooses between one statement (pass the pool) and one
// transaction (pass the tx). Methods that must write several rows as a unit use
// the runner supplied at construction, which is what makes an aggregate
// impossible to half-write.
//
// Tenant scoping is structural, not conventional: every statement against
// organization_memberships or audit_events takes an orgID and puts it in the
// WHERE clause, so a method cannot be called without naming a tenant, and a
// call naming the wrong tenant matches nothing.
type Repository struct {
	txs TransactionRunner
}

// NewRepository returns a repository. txs may be nil when the caller only uses
// single-statement methods; the multi-row helpers report that clearly rather
// than writing half an aggregate.
func NewRepository(txs TransactionRunner) *Repository { return &Repository{txs: txs} }

// Column lists read identifiers with an explicit ::text cast, so no Go type in
// this module depends on a pgx UUID codec, and parameters are sent as text with
// an explicit ::uuid cast at the boundary.
const (
	organizationColumns = `id::text AS id,
		name,
		slug,
		timezone,
		status,
		created_at,
		updated_at`

	// email is cast to text because the column is citext: the cast pins the wire
	// type this module decodes instead of leaving it to a type map's handling of
	// extension OIDs.
	userColumns = `id::text AS id,
		email::text AS email,
		display_name,
		COALESCE(password_hash, '') AS password_hash,
		COALESCE(auth_subject, '') AS auth_subject,
		status,
		last_login_at,
		created_at,
		updated_at`

	membershipColumns = `id::text AS id,
		org_id::text AS org_id,
		user_id::text AS user_id,
		role,
		status,
		COALESCE(invited_by::text, '') AS invited_by,
		created_at,
		updated_at`

	sessionColumns = `id::text AS id,
		user_id::text AS user_id,
		token_hash,
		token_hint,
		expires_at,
		revoked_at,
		last_used_at,
		COALESCE(host(created_ip), '') AS created_ip,
		user_agent,
		created_at`

	auditColumns = `id::text AS id,
		org_id::text AS org_id,
		actor_type,
		COALESCE(actor_id, '') AS actor_id,
		action,
		target_type,
		target_id::text AS target_id,
		outcome,
		COALESCE(reason, '') AS reason,
		COALESCE(correlation_id, '') AS correlation_id,
		COALESCE(request_id, '') AS request_id,
		metadata,
		created_at`
)

// Constraint names from 0001_identity.sql. Matching a violation by constraint
// name rather than by message text keeps this mapping valid across Postgres
// versions and locales.
const (
	constraintUserEmail        = "users_email_key"
	constraintUserAuthSubject  = "users_auth_subject_key"
	constraintOrganizationSlug = "organizations_slug_key"
	constraintMembershipPair   = "organization_memberships_org_user_key"
	constraintSessionTokenHash = "auth_sessions_token_hash_key"

	pgUniqueViolation = "23505"
)

// rowScanner is satisfied by both pgx.Row and pgx.Rows, so one scan function
// serves a lookup and a list without duplicating the column order.
type rowScanner interface {
	Scan(dest ...any) error
}

// failure wraps a query error with the operation that produced it, translating a
// recognised unique violation into the domain sentinel callers branch on.
func failure(op string, err error) error {
	if d := domainViolation(err); d != nil {
		return fmt.Errorf("identity: %s: %w", op, d)
	}
	return fmt.Errorf("identity: %s: %w", op, err)
}

// scanFailure classifies a Scan or Query error. missing names the sentinel a
// zero-row result means for this particular query, which is why callers pass it:
// an absent membership is ErrNotMember, an absent organization is ErrNotFound.
func scanFailure(op string, err error, missing error) error {
	if errors.Is(err, db.ErrNoRows) {
		if missing == nil {
			missing = ErrNotFound
		}
		return fmt.Errorf("identity: %s: %w", op, missing)
	}
	return failure(op, err)
}

// domainViolation maps a unique violation to its meaning, or nil when err is not
// one.
func domainViolation(err error) error {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != pgUniqueViolation {
		return nil
	}
	switch pgErr.ConstraintName {
	case constraintUserEmail:
		return ErrDuplicateEmail
	case constraintUserAuthSubject:
		return ErrDuplicateAuthSubject
	case constraintOrganizationSlug:
		return ErrDuplicateSlug
	case constraintMembershipPair:
		return ErrAlreadyMember
	case constraintSessionTokenHash:
		return ErrDuplicateToken
	default:
		return nil
	}
}

// atomically runs fn inside the caller's transaction when q already is one, and
// inside a fresh transaction otherwise. Without this, handing the repository a
// pool would silently turn a three-row write into three independent commits.
func (r *Repository) atomically(ctx context.Context, q db.Querier, fn func(ctx context.Context, tx db.Querier) error) error {
	if tx, ok := q.(pgx.Tx); ok {
		return fn(ctx, tx)
	}
	if r.txs == nil {
		return fmt.Errorf("identity: repository has no transaction runner: %w", ErrInvalidInput)
	}
	return r.txs.Tx(ctx, fn)
}

// nullable renders an empty string as a NULL parameter, so the optional text
// columns keep one representation (empty in Go, NULL in the row) instead of
// mixing ” and NULL for the same absence.
func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// Organizations.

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
	if in.Owner.PasswordHash == "" && in.Owner.AuthSubject == "" {
		return OrganizationAggregate{}, fmt.Errorf("identity: create organization: owner needs credentials or an external subject: %w", ErrInvalidInput)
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
			Role:   RoleOwner,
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

// CreateUser writes one user row by itself. The schema refuses an identity with
// neither a password hash nor an auth subject, so a user who could never
// authenticate cannot be persisted by accident; an email already in use reports
// ErrDuplicateEmail.
func (r *Repository) CreateUser(ctx context.Context, q db.Querier, u User) (User, error) {
	if u.ID == "" {
		u.ID = ids.New()
	}
	if u.PasswordHash == "" && u.AuthSubject == "" {
		return User{}, fmt.Errorf("identity: create user: %w", ErrInvalidInput)
	}
	status := u.Status
	if status == "" {
		status = UserActive
	}
	if !status.Valid() {
		return User{}, fmt.Errorf("identity: create user status %q: %w", status, ErrInvalidInput)
	}

	out, err := scanUser(q.QueryRow(ctx, `
		INSERT INTO users (id, email, display_name, password_hash, auth_subject, status)
		VALUES ($1::uuid, $2, $3, NULLIF($4, ''), NULLIF($5, ''), $6)
		RETURNING `+userColumns,
		u.ID, NormalizeEmail(u.Email), u.DisplayName, u.PasswordHash, u.AuthSubject, string(status)))
	if err != nil {
		return User{}, failure("create user", err)
	}
	return out, nil
}

// GetUser reads a user by id. Like the other identity reads it returns the stored
// password hash, because verification is the reason a caller asks for one identity;
// keeping it out of returned values is the service's job at its boundary, not a
// projection the repository can guess at.
func (r *Repository) GetUser(ctx context.Context, q db.Querier, userID string) (User, error) {
	out, err := scanUser(q.QueryRow(ctx, `
		SELECT `+userColumns+`
		FROM users
		WHERE id = $1::uuid`, userID))
	if err != nil {
		return User{}, scanFailure("get user", err, ErrNotFound)
	}
	return out, nil
}

// GetUserByEmail looks up an identity by address.
//
// users has no org_id (see 0001_identity.sql: it and organizations are the two
// tables that precede tenancy), so this read cannot be tenant-scoped. It returns
// an identity, never a permission: callers must still resolve memberships.
func (r *Repository) GetUserByEmail(ctx context.Context, q db.Querier, email string) (User, error) {
	out, err := scanUser(q.QueryRow(ctx, `
		SELECT `+userColumns+`
		FROM users
		WHERE email = $1`, NormalizeEmail(email)))
	if err != nil {
		return User{}, scanFailure("get user by email", err, ErrNotFound)
	}
	return out, nil
}

// GetUserByAuthSubject looks up an identity asserted by an external provider.
func (r *Repository) GetUserByAuthSubject(ctx context.Context, q db.Querier, subject string) (User, error) {
	if subject == "" {
		return User{}, fmt.Errorf("identity: get user by auth subject: empty subject: %w", ErrInvalidInput)
	}
	out, err := scanUser(q.QueryRow(ctx, `
		SELECT `+userColumns+`
		FROM users
		WHERE auth_subject = $1`, subject))
	if err != nil {
		return User{}, scanFailure("get user by auth subject", err, ErrNotFound)
	}
	return out, nil
}

// UpsertUserByAuthSubject provisions or refreshes the application identity behind
// an external subject, which is how AUTH_MODE=supabase attaches a JWT to a user
// row without a password.
//
// One statement with ON CONFLICT, so two concurrent first-logins cannot both
// "create then notice the other won". It never writes password_hash or status:
// disabling an account must not be undone by the person who was disabled signing
// in through the IdP.
func (r *Repository) UpsertUserByAuthSubject(ctx context.Context, q db.Querier, u User) (User, error) {
	if u.AuthSubject == "" {
		return User{}, fmt.Errorf("identity: upsert by auth subject: empty subject: %w", ErrInvalidInput)
	}
	if u.ID == "" {
		u.ID = ids.New()
	}
	status := u.Status
	if status == "" {
		status = UserActive
	}
	out, err := scanUser(q.QueryRow(ctx, `
		INSERT INTO users (id, email, display_name, auth_subject, status)
		VALUES ($1::uuid, $2, $3, $4, $5)
		ON CONFLICT (auth_subject) DO UPDATE SET
			email        = EXCLUDED.email,
			display_name = EXCLUDED.display_name
		RETURNING `+userColumns,
		u.ID, NormalizeEmail(u.Email), u.DisplayName, u.AuthSubject, string(status)))
	if err != nil {
		return User{}, failure("upsert user by auth subject", err)
	}
	return out, nil
}

// MarkLogin records the timestamp of a successful authentication and returns the
// refreshed row.
func (r *Repository) MarkLogin(ctx context.Context, q db.Querier, userID string, at time.Time) (User, error) {
	out, err := scanUser(q.QueryRow(ctx, `
		UPDATE users
		SET last_login_at = $2
		WHERE id = $1::uuid
		RETURNING `+userColumns, userID, at))
	if err != nil {
		return User{}, scanFailure("mark login", err, ErrNotFound)
	}
	return out, nil
}

// SetUserPassword replaces the stored digest. It exists for the rehash-on-login
// path, which is the only way raised argon2 parameters ever reach accounts that
// already exist.
func (r *Repository) SetUserPassword(ctx context.Context, q db.Querier, userID, passwordHash string) (User, error) {
	if passwordHash == "" {
		return User{}, fmt.Errorf("identity: set user password: empty hash: %w", ErrInvalidInput)
	}
	out, err := scanUser(q.QueryRow(ctx, `
		UPDATE users
		SET password_hash = $2
		WHERE id = $1::uuid
		RETURNING `+userColumns, userID, passwordHash))
	if err != nil {
		return User{}, scanFailure("set user password", err, ErrNotFound)
	}
	return out, nil
}

// Memberships.

// CreateMembership inserts one membership row. The tenant travels with the row being
// created rather than as a separate argument, because there is nothing to scope a
// write against yet; the caller still has to put the right OrgID in it, and every
// later read and update of that row is org-filtered by parameter. A duplicate
// (org, user) pair reports ErrAlreadyMember.
func (r *Repository) CreateMembership(ctx context.Context, q db.Querier, m Membership) (Membership, error) {
	if m.ID == "" {
		m.ID = ids.New()
	}
	if m.Role == "" {
		m.Role = RoleAgent
	}
	if !m.Role.Valid() {
		return Membership{}, fmt.Errorf("identity: create membership role %q: %w", m.Role, ErrInvalidRole)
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
func (r *Repository) UpdateMembershipRole(ctx context.Context, q db.Querier, orgID, userID string, role Role) (Membership, error) {
	if !role.Valid() {
		return Membership{}, fmt.Errorf("identity: update membership role %q: %w", role, ErrInvalidRole)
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

// Sessions.

// CreateSession persists a session row. Only the token digest and its 8 character
// hint are columns, so a stolen dump cannot be used to authenticate; created_at is
// stamped by the database, which keeps expiry independent of app clock skew and
// means the schema's "expires after creation" rule is checked against the same clock.
func (r *Repository) CreateSession(ctx context.Context, q db.Querier, s Session) (Session, error) {
	if s.ID == "" {
		s.ID = ids.New()
	}
	if s.TokenHash == "" || s.TokenHint == "" {
		return Session{}, fmt.Errorf("identity: create session needs a token hash and hint: %w", ErrInvalidInput)
	}
	out, err := scanSession(q.QueryRow(ctx, `
		INSERT INTO auth_sessions (id, user_id, token_hash, token_hint, expires_at, created_ip, user_agent)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6::inet, $7)
		RETURNING `+sessionColumns,
		s.ID, s.UserID, s.TokenHash, s.TokenHint, s.ExpiresAt, nullable(s.CreatedIP), s.UserAgent))
	if err != nil {
		return Session{}, failure("create session", err)
	}
	return out, nil
}

// GetSession reads a session by its id, for revocation and operator paths that
// already hold the identifier. A request carrying a bearer token resolves through
// GetSessionByTokenHash instead, since it never knows the id.
func (r *Repository) GetSession(ctx context.Context, q db.Querier, sessionID string) (Session, error) {
	out, err := scanSession(q.QueryRow(ctx, `
		SELECT `+sessionColumns+`
		FROM auth_sessions
		WHERE id = $1::uuid`, sessionID))
	if err != nil {
		return Session{}, scanFailure("get session", err, ErrNotFound)
	}
	return out, nil
}

// GetSessionByTokenHash resolves a bearer token's session. The hash, never the
// token, is the parameter and the lookup column, and the unique index on it means
// a correct token resolves in one index probe.
func (r *Repository) GetSessionByTokenHash(ctx context.Context, q db.Querier, tokenHash string) (Session, error) {
	out, err := scanSession(q.QueryRow(ctx, `
		SELECT `+sessionColumns+`
		FROM auth_sessions
		WHERE token_hash = $1`, tokenHash))
	if err != nil {
		return Session{}, scanFailure("get session by token hash", err, ErrSessionExpired)
	}
	return out, nil
}

// TouchSession records that a session's token was presented. Callers must ask
// Session.TouchDue first; this method does no rate limiting of its own, which is
// what keeps the policy testable without a database.
func (r *Repository) TouchSession(ctx context.Context, q db.Querier, sessionID string, at time.Time) error {
	tag, err := q.Exec(ctx, `
		UPDATE auth_sessions
		SET last_used_at = $2
		WHERE id = $1::uuid AND revoked_at IS NULL`, sessionID, at)
	if err != nil {
		return failure("touch session", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("identity: touch session: %w", ErrSessionExpired)
	}
	return nil
}

// RevokeSession ends a session by id. An already-revoked session reports
// ErrSessionExpired rather than success: a caller checking "did I log this
// session out" needs the truth.
func (r *Repository) RevokeSession(ctx context.Context, q db.Querier, sessionID string, at time.Time) error {
	tag, err := q.Exec(ctx, `
		UPDATE auth_sessions
		SET revoked_at = $2
		WHERE id = $1::uuid AND revoked_at IS NULL`, sessionID, at)
	if err != nil {
		return failure("revoke session", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("identity: revoke session: %w", ErrSessionExpired)
	}
	return nil
}

// Audit events.
//
// audit_events is append-only and a database trigger rejects UPDATE and DELETE.
// This repository therefore offers no mutation or removal for it, and a caller
// who wants to "correct" an audit record is asking for a second event that
// explains the first.

// AppendAudit writes one event. It takes the Querier so a service can commit its
// decision and its evidence together: an audit row that can be lost while the
// action it describes survives is not evidence.
func (r *Repository) AppendAudit(ctx context.Context, q db.Querier, event AuditEvent) (AuditEvent, error) {
	// Defaults come first: "no outcome stated" means success, which is exactly what
	// the column default in audit_events says. Validating before that would reject
	// the empty value the schema is prepared to accept.
	if event.ID == "" {
		event.ID = ids.New()
	}
	if event.Outcome == "" {
		event.Outcome = AuditSucceeded
	}
	if err := event.Validate(); err != nil {
		return AuditEvent{}, err
	}

	metadata := "{}"
	if event.Metadata != (AuditMetadata{}) {
		raw, err := json.Marshal(event.Metadata)
		if err != nil {
			return AuditEvent{}, fmt.Errorf("identity: append audit metadata: %w", err)
		}
		metadata = string(raw)
	}

	out, err := scanAudit(q.QueryRow(ctx, `
		INSERT INTO audit_events (
			id, org_id, actor_type, actor_id, action, target_type, target_id,
			outcome, reason, correlation_id, request_id, metadata
		)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, $7::uuid, $8, $9, $10, $11, $12::jsonb)
		RETURNING `+auditColumns,
		event.ID, event.OrgID, string(event.ActorType), nullable(event.ActorID),
		event.Action, event.TargetType, event.TargetID, string(event.Outcome),
		nullable(event.Reason), nullable(event.CorrelationID), nullable(event.RequestID), metadata))
	if err != nil {
		return AuditEvent{}, failure("append audit", err)
	}
	return out, nil
}

// AuditFilter narrows an audit read. Every field is optional; an empty filter
// still returns only the named tenant's rows.
type AuditFilter struct {
	Actions    []string
	ActorTypes []ActorType
	TargetType string
	TargetID   string
	From       *time.Time
	To         *time.Time
	// Limit bounds the page. Zero means DefaultAuditLimit, and a large limit is
	// clamped: audit is append-heavy and unbounded reads of it are a memory
	// incident waiting for a busy tenant.
	Limit int
}

// DefaultAuditLimit is the page size when a caller does not ask for one.
const DefaultAuditLimit = 100

// maxAuditLimit caps any single read.
const maxAuditLimit = 1000

// ListAudit reads a tenant's history, newest first.
//
// The filter is assembled from a fixed list of predicates with numbered
// placeholders, so no caller-supplied text ever reaches the SQL string.
func (r *Repository) ListAudit(ctx context.Context, q db.Querier, orgID string, filter AuditFilter) ([]AuditEvent, error) {
	limit := filter.Limit
	if limit <= 0 {
		limit = DefaultAuditLimit
	}
	if limit > maxAuditLimit {
		limit = maxAuditLimit
	}

	var (
		clause = []string{"org_id = $1::uuid"}
		args   = []any{orgID}
	)
	next := func() string {
		n := len(args) + 1
		return fmt.Sprintf("$%d", n)
	}
	if len(filter.Actions) > 0 {
		clause = append(clause, "action = ANY("+next()+")")
		args = append(args, toStrings(filter.Actions))
	}
	if len(filter.ActorTypes) > 0 {
		clause = append(clause, "actor_type = ANY("+next()+")")
		args = append(args, toStrings(filter.ActorTypes))
	}
	if filter.TargetType != "" {
		clause = append(clause, "target_type = "+next())
		args = append(args, filter.TargetType)
	}
	if filter.TargetID != "" {
		clause = append(clause, "target_id = "+next()+"::uuid")
		args = append(args, filter.TargetID)
	}
	if filter.From != nil {
		clause = append(clause, "created_at >= "+next())
		args = append(args, *filter.From)
	}
	if filter.To != nil {
		clause = append(clause, "created_at <= "+next())
		args = append(args, *filter.To)
	}
	args = append(args, limit)

	rows, err := q.Query(ctx, `
		SELECT `+auditColumns+`
		FROM audit_events
		WHERE `+strings.Join(clause, " AND ")+`
		ORDER BY created_at DESC, id DESC
		LIMIT $`+fmt.Sprint(len(args)), args...)
	if err != nil {
		return nil, failure("list audit", err)
	}
	defer rows.Close()

	var out []AuditEvent
	for rows.Next() {
		e, err := scanAudit(rows)
		if err != nil {
			return nil, failure("list audit", err)
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, failure("list audit", err)
	}
	return out, nil
}

// toStrings flattens a typed string slice for an = ANY(...) comparison, keeping
// the Go vocabulary types while the SQL stays parameterised.
func toStrings[T ~string](in []T) []string {
	out := make([]string, len(in))
	for i, v := range in {
		out[i] = string(v)
	}
	return out
}

// Row scanners. The column order in each must match the corresponding *Columns
// constant; a mismatch is a type error at Scan time, which is loud enough to
// catch in a test rather than silently mislabelled data.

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

func scanUser(row rowScanner) (User, error) {
	var (
		u             User
		email, status string
	)
	if err := row.Scan(&u.ID, &email, &u.DisplayName, &u.PasswordHash, &u.AuthSubject,
		&status, &u.LastLoginAt, &u.CreatedAt, &u.UpdatedAt); err != nil {
		return User{}, err
	}
	// The address is citext in the row and lower-case text here: one
	// representation for one value, decided by this module rather than by the
	// column type.
	u.Email = NormalizeEmail(email)
	if !UserStatus(status).Valid() {
		return User{}, fmt.Errorf("identity: user status %q: %w", status, ErrInvalidInput)
	}
	u.Status = UserStatus(status)
	return u, nil
}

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
	parsed, err := ParseRole(role)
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

func scanSession(row rowScanner) (Session, error) {
	var s Session
	if err := row.Scan(&s.ID, &s.UserID, &s.TokenHash, &s.TokenHint, &s.ExpiresAt,
		&s.RevokedAt, &s.LastUsedAt, &s.CreatedIP, &s.UserAgent, &s.CreatedAt); err != nil {
		return Session{}, err
	}
	return s, nil
}

func scanAudit(row rowScanner) (AuditEvent, error) {
	var (
		e        AuditEvent
		actor    string
		outcome  string
		raw      []byte
		metadata AuditMetadata
	)
	if err := row.Scan(&e.ID, &e.OrgID, &actor, &e.ActorID, &e.Action, &e.TargetType,
		&e.TargetID, &outcome, &e.Reason, &e.CorrelationID, &e.RequestID, &raw, &e.CreatedAt); err != nil {
		return AuditEvent{}, err
	}
	e.ActorType = ActorType(actor)
	e.Outcome = AuditOutcome(outcome)
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &metadata); err != nil {
			return AuditEvent{}, fmt.Errorf("identity: audit metadata: %w", err)
		}
		e.Metadata = metadata
	}
	return e, nil
}
