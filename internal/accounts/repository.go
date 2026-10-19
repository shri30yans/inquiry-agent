package accounts

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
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
// organization_memberships and audit_events.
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
		COALESCE(auth_subject, '') AS auth_subject,
		status,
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
