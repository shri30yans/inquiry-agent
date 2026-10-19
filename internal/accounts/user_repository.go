package accounts

import (
	"context"
	"fmt"
	"strings"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

// An email already in use reports ErrDuplicateEmail.
func (r *Repository) CreateUser(ctx context.Context, q db.Querier, u User) (User, error) {
	if u.ID == "" {
		u.ID = ids.New()
	}
	if u.AuthSubject == "" {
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
		INSERT INTO users (id, email, display_name, auth_subject, status)
		VALUES ($1::uuid, $2, $3, $4, $5)
		RETURNING `+userColumns,
		u.ID, NormalizeEmail(u.Email), u.DisplayName, u.AuthSubject, string(status)))
	if err != nil {
		return User{}, failure("create user", err)
	}
	return out, nil
}

// GetUser reads an app profile by id.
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

// LinkUserByVerifiedEmail attaches an external subject to a legacy profile.
// The caller must have independently verified control of the email address.
func (r *Repository) LinkUserByVerifiedEmail(ctx context.Context, q db.Querier, email, subject, displayName string) (User, error) {
	if NormalizeEmail(email) == "" || strings.TrimSpace(subject) == "" {
		return User{}, fmt.Errorf("identity: link profile: email and subject are required: %w", ErrInvalidInput)
	}
	out, err := scanUser(q.QueryRow(ctx, `
		UPDATE users
		SET auth_subject = $2,
		    display_name = CASE WHEN $3 <> '' THEN $3 ELSE display_name END
		WHERE email = $1 AND auth_subject IS NULL
		RETURNING `+userColumns,
		NormalizeEmail(email), strings.TrimSpace(subject), strings.TrimSpace(displayName)))
	if err != nil {
		return User{}, scanFailure("link profile by verified email", err, ErrNotFound)
	}
	return out, nil
}

// UpsertUserByAuthSubject maps a verified Supabase user to an app profile.
func (r *Repository) UpsertUserByAuthSubject(ctx context.Context, q db.Querier, u User) (User, error) {
	if u.AuthSubject == "" {
		return User{}, fmt.Errorf("identity: upsert by auth subject: empty subject: %w", ErrInvalidInput)
	}
	status := u.Status
	if status == "" {
		status = UserActive
	}
	if u.ID == "" {
		u.ID = ids.New()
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

// Memberships.

// CreateMembership inserts one membership row. The tenant travels with the row being
// created rather than as a separate argument, because there is nothing to scope a
// write against yet; the caller still has to put the right OrgID in it, and every
// later read and update of that row is org-filtered by parameter. A duplicate

func scanUser(row rowScanner) (User, error) {
	var (
		u             User
		email, status string
	)
	if err := row.Scan(&u.ID, &email, &u.DisplayName, &u.AuthSubject,
		&status, &u.CreatedAt, &u.UpdatedAt); err != nil {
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
