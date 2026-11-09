package transactionalemail

import (
	"context"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

type outboxRepository struct{ q db.Querier }

type idempotencyRecord struct {
	ID   string
	Hash []byte
}
type enqueueRecord struct {
	ID, Key, Recipient, Template, Ciphertext string
	Hash                                     []byte
}
type claimedOutboxItem struct {
	ID, Recipient, Template, Ciphertext, LeaseToken string
	Attempts                                        int
}
type outboxLease struct {
	ID, Token string
	At        time.Time
}
type outboxSendResult struct {
	Lease     outboxLease
	MessageID string
}
type outboxFailure struct {
	Lease       outboxLease
	Status      string
	NextAttempt time.Time
	Detail      string
	SentAt      any
}
type suppressionEvent struct{ MessageID, Kind string }
type suppressionRecord struct{ Recipient, Reason, MessageID string }

func (r outboxRepository) findByKey(ctx context.Context, q db.Querier, key string) (idempotencyRecord, error) {
	var record idempotencyRecord
	err := q.QueryRow(ctx, `SELECT id::text,payload_hash FROM transactional_email_outbox WHERE idempotency_key=$1`, key).Scan(&record.ID, &record.Hash)
	return record, err
}

func (r outboxRepository) insert(ctx context.Context, q db.Querier, in enqueueRecord) (string, error) {
	var id string
	err := q.QueryRow(ctx, `INSERT INTO transactional_email_outbox (id,idempotency_key,recipient,template,payload_ciphertext,payload_hash) VALUES ($1::uuid,$2,$3,$4,$5,$6) ON CONFLICT (idempotency_key) DO NOTHING RETURNING id::text`, in.ID, in.Key, in.Recipient, in.Template, in.Ciphertext, in.Hash).Scan(&id)
	return id, err
}

func (r outboxRepository) status(ctx context.Context, key string) (string, error) {
	var status string
	err := r.q.QueryRow(ctx, `SELECT status FROM transactional_email_outbox WHERE idempotency_key=$1`, key).Scan(&status)
	return status, err
}

func (r outboxRepository) suppressed(ctx context.Context, q db.Querier, recipient string) (bool, error) {
	var suppressed bool
	err := q.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM transactional_email_suppressions WHERE recipient=$1)`, recipient).Scan(&suppressed)
	return suppressed, err
}

func (r outboxRepository) claim(ctx context.Context, now time.Time, attempts, limit int, lease time.Duration) ([]claimedOutboxItem, error) {
	rows, err := r.q.Query(ctx, `WITH due AS (SELECT id FROM transactional_email_outbox WHERE ((status='pending' AND next_attempt_at <= $1) OR (status='processing' AND lease_until <= $1)) AND attempts < $2 ORDER BY next_attempt_at,created_at FOR UPDATE SKIP LOCKED LIMIT $3) UPDATE transactional_email_outbox o SET status='processing',attempts=o.attempts+1,lease_until=$1+($4 * interval '1 microsecond'),lease_token=gen_random_uuid(),updated_at=$1 FROM due WHERE o.id=due.id RETURNING o.id::text,o.recipient,o.template,o.payload_ciphertext,o.attempts,o.lease_token::text`, now, attempts, limit, lease.Microseconds())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]claimedOutboxItem, 0, limit)
	for rows.Next() {
		var item claimedOutboxItem
		if err := rows.Scan(&item.ID, &item.Recipient, &item.Template, &item.Ciphertext, &item.Attempts, &item.LeaseToken); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

func (r outboxRepository) deadLetterExhausted(ctx context.Context, now time.Time, attempts int) error {
	_, err := r.q.Exec(ctx, `UPDATE transactional_email_outbox SET status='dead',lease_until=NULL,lease_token=NULL,last_error=COALESCE(last_error,'maximum delivery attempts reached'),updated_at=$1 WHERE attempts >= $2 AND ((status='pending' AND next_attempt_at <= $1) OR (status='processing' AND lease_until <= $1))`, now, attempts)
	return err
}

func (r outboxRepository) suppressLease(ctx context.Context, in outboxLease) (int64, error) {
	cmd, err := r.q.Exec(ctx, `UPDATE transactional_email_outbox SET status='dead',lease_until=NULL,lease_token=NULL,last_error='recipient suppressed after bounce or complaint',updated_at=$3 WHERE id=$1::uuid AND status='processing' AND lease_token=$2::uuid`, in.ID, in.Token, in.At)
	return cmd.RowsAffected(), err
}

func (r outboxRepository) markSent(ctx context.Context, in outboxSendResult, now time.Time) (int64, error) {
	cmd, err := r.q.Exec(ctx, `UPDATE transactional_email_outbox SET status='sent',lease_until=NULL,lease_token=NULL,provider_message_id=NULLIF($2,''),last_error=NULL,sent_at=$3,updated_at=$3 WHERE id=$1::uuid AND status='processing' AND lease_token=$4::uuid`, in.Lease.ID, in.MessageID, now, in.Lease.Token)
	return cmd.RowsAffected(), err
}

func (r outboxRepository) markFailed(ctx context.Context, in outboxFailure) (int64, error) {
	cmd, err := r.q.Exec(ctx, `UPDATE transactional_email_outbox SET status=$2,lease_until=NULL,lease_token=NULL,next_attempt_at=$3,last_error=$4,sent_at=$5,updated_at=$6 WHERE id=$1::uuid AND status='processing' AND lease_token=$7::uuid`, in.Lease.ID, in.Status, in.NextAttempt, in.Detail, in.SentAt, in.Lease.At, in.Lease.Token)
	return cmd.RowsAffected(), err
}

func (r outboxRepository) recordSuppressionEvent(ctx context.Context, tx db.Querier, in suppressionEvent) (bool, error) {
	cmd, err := tx.Exec(ctx, `INSERT INTO transactional_email_events(sns_message_id,event_type) VALUES($1,$2) ON CONFLICT(sns_message_id) DO NOTHING`, in.MessageID, in.Kind)
	return cmd.RowsAffected() != 0, err
}

func (r outboxRepository) addSuppression(ctx context.Context, tx db.Querier, in suppressionRecord) error {
	_, err := tx.Exec(ctx, `INSERT INTO transactional_email_suppressions(recipient,reason,sns_message_id) VALUES($1,$2,$3) ON CONFLICT(recipient) DO NOTHING`, in.Recipient, in.Reason, in.MessageID)
	return err
}
