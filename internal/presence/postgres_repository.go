package presence

import (
	"context"
	"time"
)

func (r *PostgresRepository) Heartbeat(ctx context.Context, org, user string) error {
	_, err := r.q.Exec(ctx, `INSERT INTO organization_member_presence(org_id,user_id,last_seen_at)
		SELECT m.org_id,m.user_id,now() FROM organization_memberships m JOIN users u ON u.id=m.user_id
		WHERE m.org_id=$1::uuid AND m.user_id=$2::uuid AND m.status='active' AND u.status='active'
		ON CONFLICT(org_id,user_id) DO UPDATE SET last_seen_at=EXCLUDED.last_seen_at`, org, user)
	return err
}

func (r *PostgresRepository) SetStatus(ctx context.Context, org, user string, status Status) error {
	_, err := r.q.Exec(ctx, `INSERT INTO organization_member_presence(org_id,user_id,status)
		SELECT m.org_id,m.user_id,$3 FROM organization_memberships m JOIN users u ON u.id=m.user_id
		WHERE m.org_id=$1::uuid AND m.user_id=$2::uuid AND m.status='active' AND u.status='active'
		ON CONFLICT(org_id,user_id) DO UPDATE SET status=EXCLUDED.status`, org, user, status)
	return err
}

func (r *PostgresRepository) AnyAvailable(ctx context.Context, org string) (bool, error) {
	var available bool
	err := r.q.QueryRow(ctx, `SELECT EXISTS(
		SELECT 1 FROM organization_member_presence p
		JOIN organization_memberships m ON m.org_id=p.org_id AND m.user_id=p.user_id AND m.status='active'
		JOIN users u ON u.id=m.user_id AND u.status='active'
		WHERE p.org_id=$1::uuid AND p.status='available' AND p.last_seen_at >= now()-($2 * interval '1 second')
	)`, org, int(HeartbeatWindow.Seconds())).Scan(&available)
	return available, err
}

func (r *PostgresRepository) List(ctx context.Context, org string) ([]Member, error) {
	rows, err := r.q.Query(ctx, `SELECT u.id::text,u.display_name,u.email::text,m.role,
		COALESCE(p.status,'away'),COALESCE(p.status='available' AND p.last_seen_at >= now()-($2 * interval '1 second'),false),p.last_seen_at
		FROM organization_memberships m JOIN users u ON u.id=m.user_id
		LEFT JOIN organization_member_presence p ON p.org_id=m.org_id AND p.user_id=m.user_id
		WHERE m.org_id=$1::uuid AND m.status='active' AND u.status='active'
		ORDER BY lower(u.display_name),u.email`, org, int(HeartbeatWindow.Seconds()))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	members := make([]Member, 0)
	for rows.Next() {
		var member Member
		var lastSeen *time.Time
		if err := rows.Scan(&member.UserID, &member.DisplayName, &member.Email, &member.Role, &member.Status, &member.Available, &lastSeen); err != nil {
			return nil, err
		}
		member.LastSeenAt = lastSeen
		members = append(members, member)
	}
	return members, rows.Err()
}
