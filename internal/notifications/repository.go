package notifications

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

// ErrNotificationNotFound marks a notification outside the requested user scope.
var ErrNotificationNotFound = errors.New("notifications: notification not found")

// Notification is one user-facing inbox alert.
type Notification struct {
	ID             string     `json:"id"`
	ConversationID string     `json:"conversation_id"`
	Title          string     `json:"title"`
	Body           string     `json:"body"`
	CreatedAt      time.Time  `json:"created_at"`
	ReadAt         *time.Time `json:"read_at"`
}

// PostgresNotificationRepository reads and updates user-scoped notifications.
type PostgresNotificationRepository struct{ q db.Querier }

// NewPostgresNotificationRepository constructs the PostgreSQL implementation.
func NewPostgresNotificationRepository(q db.Querier) (*PostgresNotificationRepository, error) {
	if q == nil {
		return nil, errors.New("notifications: notification repository needs a querier")
	}
	return &PostgresNotificationRepository{q: q}, nil
}

// List returns the most recent notifications visible to the requested user.
func (r *PostgresNotificationRepository) List(ctx context.Context, orgID, userID string) ([]Notification, error) {
	rows, err := r.q.Query(ctx, `SELECT id::text,conversation_id::text,title,body,created_at,read_at FROM notifications WHERE org_id=$1::uuid AND user_id=$2::uuid ORDER BY read_at NULLS FIRST,created_at DESC LIMIT 50`, orgID, userID)
	if err != nil {
		return nil, fmt.Errorf("notifications: list notifications: %w", err)
	}
	defer rows.Close()
	items := make([]Notification, 0)
	for rows.Next() {
		var item Notification
		if err := rows.Scan(&item.ID, &item.ConversationID, &item.Title, &item.Body, &item.CreatedAt, &item.ReadAt); err != nil {
			return nil, fmt.Errorf("notifications: scan notification: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("notifications: read notifications: %w", err)
	}
	return items, nil
}

// MarkRead records that one notification was read by its owner.
func (r *PostgresNotificationRepository) MarkRead(ctx context.Context, orgID, userID, id string) error {
	result, err := r.q.Exec(ctx, `UPDATE notifications SET read_at=COALESCE(read_at,now()) WHERE id=$1::uuid AND org_id=$2::uuid AND user_id=$3::uuid`, id, orgID, userID)
	if err != nil {
		return fmt.Errorf("notifications: mark notification read: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrNotificationNotFound
	}
	return nil
}
