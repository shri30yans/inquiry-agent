package invites

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/identity"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

type Repository struct{}

type rowScanner interface{ Scan(...any) error }

func failure(op string, err error) error { return fmt.Errorf("invites: %s: %w", op, err) }

func scanFailure(op string, err, missing error) error {
	if errors.Is(err, db.ErrNoRows) {
		return fmt.Errorf("invites: %s: %w", op, missing)
	}
	return failure(op, err)
}

// Invite link persistence. Lookups by token use the digest; the token itself
// never reaches the database.

const inviteLinkColumns = `id::text AS id,
		org_id::text AS org_id,
		role,
		note,
		created_by::text AS created_by,
		created_at,
		expires_at,
		COALESCE(accepted_by::text, '') AS accepted_by,
		accepted_at,
		revoked_at`

// CreateInviteLink stores a link and the digest of its token.
func (r *Repository) CreateInviteLink(ctx context.Context, q db.Querier, link InviteLink, tokenHash string) (InviteLink, error) {
	out, err := scanInviteLink(q.QueryRow(ctx, `
		INSERT INTO workspace_invitations (id, org_id, role, note, token_hash, created_by, created_at, expires_at)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6::uuid, $7, $8)
		RETURNING `+inviteLinkColumns,
		link.ID, link.OrgID, string(link.Role), link.Note, tokenHash, link.CreatedBy, link.CreatedAt, link.ExpiresAt))
	if err != nil {
		return InviteLink{}, failure("create invite link", err)
	}
	return out, nil
}

// ListOpenInviteLinks returns the tenant's unaccepted, unrevoked, unexpired links, newest first.
func (r *Repository) ListOpenInviteLinks(ctx context.Context, q db.Querier, orgID string, now time.Time) ([]InviteLink, error) {
	rows, err := q.Query(ctx, `
		SELECT `+inviteLinkColumns+`
		FROM workspace_invitations
		WHERE org_id = $1::uuid AND accepted_at IS NULL AND revoked_at IS NULL AND expires_at > $2
		ORDER BY created_at DESC`, orgID, now)
	if err != nil {
		return nil, failure("list invite links", err)
	}
	defer rows.Close()

	var out []InviteLink
	for rows.Next() {
		link, err := scanInviteLink(rows)
		if err != nil {
			return nil, failure("list invite links", err)
		}
		out = append(out, link)
	}
	if err := rows.Err(); err != nil {
		return nil, failure("list invite links", err)
	}
	return out, nil
}

// GetInviteLinkByTokenHash finds a link from its token digest. The digest is
// the whole scope: possession of the token is what authorizes the lookup.
func (r *Repository) GetInviteLinkByTokenHash(ctx context.Context, q db.Querier, tokenHash string) (InviteLink, error) {
	out, err := scanInviteLink(q.QueryRow(ctx, `
		SELECT `+inviteLinkColumns+`
		FROM workspace_invitations
		WHERE token_hash = $1`, tokenHash))
	if err != nil {
		return InviteLink{}, scanFailure("get invite link", err, ErrNotFound)
	}
	return out, nil
}

// LockInviteLinkByTokenHash reads a link with FOR UPDATE so two concurrent
// acceptances serialize and only the first can consume it.
func (r *Repository) LockInviteLinkByTokenHash(ctx context.Context, q db.Querier, tokenHash string) (InviteLink, error) {
	out, err := scanInviteLink(q.QueryRow(ctx, `
		SELECT `+inviteLinkColumns+`
		FROM workspace_invitations
		WHERE token_hash = $1
		FOR UPDATE`, tokenHash))
	if err != nil {
		return InviteLink{}, scanFailure("lock invite link", err, ErrNotFound)
	}
	return out, nil
}

// MarkInviteLinkAccepted consumes a link. It affects only an open link, so a
// stale caller cannot re-accept one.
func (r *Repository) MarkInviteLinkAccepted(ctx context.Context, q db.Querier, linkID, userID string, at time.Time) error {
	tag, err := q.Exec(ctx, `
		UPDATE workspace_invitations
		SET accepted_by = $2::uuid, accepted_at = $3
		WHERE id = $1::uuid AND accepted_at IS NULL AND revoked_at IS NULL`, linkID, userID, at)
	if err != nil {
		return failure("accept invite link", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrInviteLinkUnusable
	}
	return nil
}

// RevokeInviteLink revokes an open link in one tenant.
func (r *Repository) RevokeInviteLink(ctx context.Context, q db.Querier, orgID, linkID string, at time.Time) error {
	tag, err := q.Exec(ctx, `
		UPDATE workspace_invitations
		SET revoked_at = $3
		WHERE org_id = $1::uuid AND id = $2::uuid AND accepted_at IS NULL AND revoked_at IS NULL`, orgID, linkID, at)
	if err != nil {
		return failure("revoke invite link", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func scanInviteLink(row rowScanner) (InviteLink, error) {
	var (
		link InviteLink
		role string
	)
	if err := row.Scan(&link.ID, &link.OrgID, &role, &link.Note, &link.CreatedBy, &link.CreatedAt, &link.ExpiresAt,
		&link.AcceptedBy, &link.AcceptedAt, &link.RevokedAt); err != nil {
		return InviteLink{}, err
	}
	link.Role = identity.Role(role)
	return link, nil
}
