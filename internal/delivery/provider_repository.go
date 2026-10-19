package delivery

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

type providerRepository struct{}
type providerMessage struct {
	ID, Status        string
	CheckedAt         *time.Time
	ReconcileRequired bool
}
type pendingDeliveryEvent struct {
	ID, AccountID string
	Payload       []byte
}

func (providerRepository) lockMessage(ctx context.Context, tx db.Querier, accountID, providerID string) (providerMessage, error) {
	var m providerMessage
	var checkedAt pgtype.Timestamptz
	err := tx.QueryRow(ctx, `SELECT id::text,delivery_status,delivery_checked_at,reconcile_required FROM messages WHERE account_id=$1::uuid AND provider_message_id=$2 AND direction='outbound' FOR UPDATE`, accountID, providerID).Scan(&m.ID, &m.Status, &checkedAt, &m.ReconcileRequired)
	if err == nil && checkedAt.Valid {
		stamp := checkedAt.Time.UTC()
		m.CheckedAt = &stamp
	}
	return m, err
}
func (providerRepository) updateStatus(ctx context.Context, tx db.Querier, id, next, detail, code string, at time.Time, statusKnown bool) error {
	if !statusKnown {
		_, err := tx.Exec(ctx, `UPDATE messages SET delivery_detail=COALESCE(NULLIF($2,''),delivery_detail),provider_error_code=COALESCE(NULLIF($3,''),provider_error_code),delivery_checked_at=GREATEST(COALESCE(delivery_checked_at,$4),$4) WHERE id=$1::uuid`, id, detail, code, at)
		return err
	}
	_, err := tx.Exec(ctx, `UPDATE messages SET delivery_status=$2,delivery_detail=NULLIF($3,''),provider_error_code=NULLIF($4,''),delivery_checked_at=GREATEST(COALESCE(delivery_checked_at,$5),$5),reconcile_required=false WHERE id=$1::uuid`, id, next, detail, code, at)
	return err
}
func (providerRepository) pendingEvents(ctx context.Context, tx db.Querier, lastError string, limit int) ([]pendingDeliveryEvent, error) {
	rows, err := tx.Query(ctx, `SELECT id::text,account_id::text,payload::text FROM provider_events WHERE provider='whatsapp_cloud' AND event_type='message.status' AND signature_verified=true AND status='received' AND last_error=$1 AND account_id IS NOT NULL AND updated_at<=now()-make_interval(secs=>LEAST(900::double precision,power(2::double precision,LEAST(attempts,10)))) ORDER BY updated_at,received_at,id FOR UPDATE SKIP LOCKED LIMIT $2`, lastError, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]pendingDeliveryEvent, 0, limit)
	for rows.Next() {
		var e pendingDeliveryEvent
		if err := rows.Scan(&e.ID, &e.AccountID, &e.Payload); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
func (providerRepository) failEvent(ctx context.Context, tx db.Querier, id, reason string) error {
	_, err := tx.Exec(ctx, `UPDATE provider_events SET status='failed',attempts=attempts+1,last_error=$2 WHERE id=$1::uuid`, id, reason)
	return err
}
func (providerRepository) finishEvent(ctx context.Context, tx db.Querier, id string, matched bool) error {
	if matched {
		_, err := tx.Exec(ctx, `UPDATE provider_events SET status='processed',attempts=attempts+1,last_error=NULL,processed_at=now() WHERE id=$1::uuid`, id)
		return err
	}
	_, err := tx.Exec(ctx, `UPDATE provider_events SET status='received',attempts=attempts+1,last_error=$2 WHERE id=$1::uuid`, id, PendingDeliveryEventError)
	return err
}
