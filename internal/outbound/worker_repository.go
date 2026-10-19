package outbound

import (
	"context"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

type dueDeliveriesQuery struct{ Limit int }
type deliveryAttempt struct {
	ID             string
	OrganizationID string
	EventType      string
	Payload        []byte
	Endpoint       string
	SealedSecret   string
}
type deliveryStart struct {
	ID          string
	At          time.Time
	MaxAttempts int
}
type deliveryResult struct {
	ID     string
	Status int
}
type deliveryFailure struct {
	ID     string
	Status int
	Detail string
	Delay  string
}

func (r *Repository) claimDue(ctx context.Context, tx db.Querier, in dueDeliveriesQuery) ([]string, error) {
	if _, err := tx.Exec(ctx, `UPDATE outbound_deliveries SET state='failed',failed_at=now(),last_error='delivery was interrupted after request execution began',next_attempt_at=now(),updated_at=now() WHERE state='executed' AND executed_at < now()-interval '30 seconds'`); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT d.id::text FROM outbound_deliveries d JOIN outbound_webhook_endpoints e ON e.org_id=d.org_id WHERE d.state IN ('requested','failed') AND d.attempt_count < $1 AND d.next_attempt_at <= now() ORDER BY d.next_attempt_at,d.requested_at FOR UPDATE OF d SKIP LOCKED LIMIT $2`, MaxAttempts, in.Limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := make([]string, 0, in.Limit)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (r *Repository) loadAttempt(ctx context.Context, id string) (deliveryAttempt, error) {
	var out deliveryAttempt
	err := r.q.QueryRow(ctx, `SELECT d.id::text,d.org_id::text,d.event_type,d.payload,e.url,e.signing_secret_ciphertext FROM outbound_deliveries d JOIN outbound_webhook_endpoints e ON e.org_id=d.org_id WHERE d.id=$1::uuid`, id).Scan(&out.ID, &out.OrganizationID, &out.EventType, &out.Payload, &out.Endpoint, &out.SealedSecret)
	return out, err
}

func (r *Repository) startAttempt(ctx context.Context, tx db.Querier, in deliveryStart) (int, error) {
	var attempt int
	err := tx.QueryRow(ctx, `UPDATE outbound_deliveries SET state='executed',attempt_count=attempt_count+1,executed_at=$2,failed_at=NULL,status_code=NULL,updated_at=$2 WHERE id=$1::uuid AND state IN ('requested','failed') AND attempt_count < $3 RETURNING attempt_count`, in.ID, in.At, in.MaxAttempts).Scan(&attempt)
	return attempt, err
}

func (r *Repository) confirmAttempt(ctx context.Context, in deliveryResult) error {
	_, err := r.q.Exec(ctx, `UPDATE outbound_deliveries SET state='confirmed',confirmed_at=now(),status_code=$2,last_error='',updated_at=now() WHERE id=$1::uuid AND state='executed'`, in.ID, in.Status)
	return err
}

func (r *Repository) failAttempt(ctx context.Context, in deliveryFailure) error {
	_, err := r.q.Exec(ctx, `UPDATE outbound_deliveries SET state='failed',failed_at=now(),status_code=NULLIF($2,0),last_error=$3,next_attempt_at=now()+$4::interval,updated_at=now() WHERE id=$1::uuid AND state='executed'`, in.ID, in.Status, in.Detail, in.Delay)
	return err
}
