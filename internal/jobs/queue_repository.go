// Package jobs owns durable background job persistence and worker leases.
// It knows no product job types: adapters register handlers at the process edge.
package jobs

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/clock"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/secrets"
)

var (
	// ErrInvalidJob marks an invalid queue operation or job value.
	ErrInvalidJob = errors.New("jobs: invalid job")
	// ErrIdempotencyReuse marks reuse of a key with different job content.
	ErrIdempotencyReuse = errors.New("jobs: idempotency key reused with different content")
	// ErrLeaseLost marks a lease token that no longer owns a running job.
	ErrLeaseLost = errors.New("jobs: lease is no longer owned")
	// ErrNotDead marks a replay request for a job that is not in the dead state.
	ErrNotDead = errors.New("jobs: job is not dead")
)

const (
	// DefaultMaxAttempts is the maximum retry count used when callers omit one.
	DefaultMaxAttempts = 8
	maxBackoff         = time.Hour
)

// TransactionRunner provides atomic queue claims and producer writes.
type TransactionRunner interface {
	Tx(ctx context.Context, fn func(ctx context.Context, tx db.Querier) error) error
}

// Queue manages durable jobs and worker leases.
type Queue struct {
	q   db.Querier
	tx  TransactionRunner
	clk clock.Clock
}

// New constructs a queue using the database, transaction runner, and clock.
func New(q db.Querier, tx TransactionRunner, clk clock.Clock) (*Queue, error) {
	if q == nil || tx == nil || clk == nil {
		return nil, fmt.Errorf("jobs: database, transaction runner and clock are required: %w", ErrInvalidJob)
	}
	return &Queue{q: q, tx: tx, clk: clk}, nil
}

// Input contains the payload and scheduling metadata for one job.
type Input struct {
	Type           string
	Payload        json.RawMessage
	IdempotencyKey string
	AvailableAt    time.Time
	MaxAttempts    int
}

// Job is a durable queue row and its current worker lease state.
type Job struct {
	ID             string
	Type           string
	Payload        json.RawMessage
	IdempotencyKey string
	Status         string
	Attempts       int
	MaxAttempts    int
	AvailableAt    time.Time
	LockedBy       string
	LeaseToken     string
	LeaseUntil     time.Time
	LastError      string
	CreatedAt      time.Time
}

// Enqueue records one idempotent job. Reusing a key for another type or payload
// returns an error instead of replacing work already accepted by the system.
func (q *Queue) Enqueue(ctx context.Context, in Input) (Job, error) {
	return q.EnqueueWith(ctx, q.q, in)
}

// EnqueueWith uses the supplied database handle, allowing producers to commit
// their domain change and its job intent in one transaction.
func (q *Queue) EnqueueWith(ctx context.Context, database db.Querier, in Input) (Job, error) {
	if database == nil {
		return Job{}, ErrInvalidJob
	}
	in.Type = strings.TrimSpace(in.Type)
	in.IdempotencyKey = strings.TrimSpace(in.IdempotencyKey)
	if len(in.Type) == 0 || len(in.Type) > 120 || len(in.IdempotencyKey) == 0 || len(in.IdempotencyKey) > 240 {
		return Job{}, ErrInvalidJob
	}
	if in.MaxAttempts == 0 {
		in.MaxAttempts = DefaultMaxAttempts
	}
	if in.MaxAttempts < 1 || in.MaxAttempts > 20 {
		return Job{}, ErrInvalidJob
	}
	payload := in.Payload
	if len(payload) == 0 {
		payload = json.RawMessage(`{}`)
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal(payload, &object); err != nil || object == nil {
		return Job{}, fmt.Errorf("jobs: payload must be a JSON object: %w", ErrInvalidJob)
	}
	canonicalPayload, err := json.Marshal(object)
	if err != nil {
		return Job{}, fmt.Errorf("jobs: encode payload: %w", err)
	}
	payload = canonicalPayload
	hash := sha256.Sum256([]byte(in.Type + "\x00" + string(payload) + "\x00" + strconv.Itoa(in.MaxAttempts)))
	available := in.AvailableAt
	if available.IsZero() {
		available = q.clk.Now()
	}
	id := ids.New()
	var inserted string
	err = database.QueryRow(ctx, `
		INSERT INTO background_jobs (id,job_type,payload,payload_hash,idempotency_key,max_attempts,available_at)
		VALUES ($1::uuid,$2,$3::jsonb,$4,$5,$6,$7)
		ON CONFLICT (idempotency_key) DO NOTHING RETURNING id::text`,
		id, in.Type, []byte(payload), hash[:], in.IdempotencyKey, in.MaxAttempts, available).Scan(&inserted)
	if err == nil {
		return scanJob(database.QueryRow(ctx, `SELECT id::text,job_type,payload,idempotency_key,status,attempts,max_attempts,available_at,COALESCE(locked_by,''),COALESCE(lease_token::text,''),COALESCE(lease_until,'epoch'::timestamptz),COALESCE(last_error,''),created_at FROM background_jobs WHERE id=$1::uuid`, inserted))
	}
	if !errors.Is(err, db.ErrNoRows) {
		return Job{}, fmt.Errorf("jobs: enqueue: %w", err)
	}
	existing, err := scanJob(database.QueryRow(ctx, `SELECT id::text,job_type,payload,idempotency_key,status,attempts,max_attempts,available_at,COALESCE(locked_by,''),COALESCE(lease_token::text,''),COALESCE(lease_until,'epoch'::timestamptz),COALESCE(last_error,''),created_at FROM background_jobs WHERE idempotency_key=$1`, in.IdempotencyKey))
	if err != nil {
		return Job{}, err
	}
	var existingHash []byte
	if err := database.QueryRow(ctx, `SELECT payload_hash FROM background_jobs WHERE id=$1::uuid`, existing.ID).Scan(&existingHash); err != nil {
		return Job{}, fmt.Errorf("jobs: read existing idempotent job: %w", err)
	}
	if string(existingHash) != string(hash[:]) {
		return Job{}, ErrIdempotencyReuse
	}
	return existing, nil
}

// Claim atomically leases due work across worker replicas. Expired leases are
// reclaimed with a new fencing token; exhausted jobs are moved to the dead list.
func (q *Queue) Claim(ctx context.Context, worker string, limit int, lease time.Duration) ([]Job, error) {
	worker = strings.TrimSpace(worker)
	if worker == "" || len(worker) > 120 || limit < 1 || limit > 500 || lease < time.Second || lease > 24*time.Hour {
		return nil, ErrInvalidJob
	}
	now := q.clk.Now()
	var out []Job
	err := q.tx.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		if _, err := tx.Exec(ctx, `UPDATE background_jobs SET status='dead',locked_by=NULL,lease_token=NULL,lease_until=NULL,last_error=COALESCE(last_error,'maximum attempts exhausted'),updated_at=$1 WHERE (status IN ('queued','retry') AND available_at<=$1 AND attempts>=max_attempts) OR (status='running' AND lease_until<=$1 AND attempts>=max_attempts)`, now); err != nil {
			return fmt.Errorf("jobs: dead-letter exhausted work: %w", err)
		}
		rows, err := tx.Query(ctx, `
			WITH due AS (
				SELECT id FROM background_jobs
				WHERE (status IN ('queued','retry') AND available_at<=$1 AND attempts<max_attempts)
				   OR (status='running' AND lease_until<=$1 AND attempts<max_attempts)
				ORDER BY available_at,created_at
				FOR UPDATE SKIP LOCKED LIMIT $2
			), claimed AS (
				UPDATE background_jobs j SET status='running',attempts=j.attempts+1,locked_by=$3,
					lease_token=gen_random_uuid(),lease_until=$4,updated_at=$1
				FROM due WHERE j.id=due.id
				RETURNING j.id::text,j.job_type,j.payload,j.idempotency_key,j.status,j.attempts,j.max_attempts,
					j.available_at,j.locked_by,j.lease_token::text,j.lease_until,COALESCE(j.last_error,''),j.created_at
			)
			SELECT * FROM claimed ORDER BY available_at,created_at`, now, limit, worker, now.Add(lease))
		if err != nil {
			return fmt.Errorf("jobs: claim: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			job, err := scanJob(rows)
			if err != nil {
				return fmt.Errorf("jobs: scan claimed job: %w", err)
			}
			out = append(out, job)
		}
		if err := rows.Err(); err != nil {
			return fmt.Errorf("jobs: read claimed jobs: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// Complete marks a job complete if the lease is still owned by this worker.
func (q *Queue) Complete(ctx context.Context, id, leaseToken string) error {
	command, err := q.q.Exec(ctx, `UPDATE background_jobs SET status='completed',locked_by=NULL,lease_token=NULL,lease_until=NULL,completed_at=$3,updated_at=$3 WHERE id=$1::uuid AND status='running' AND lease_token=$2::uuid`, id, leaseToken, q.clk.Now())
	return leaseResult("complete", command.RowsAffected(), err)
}

// Fail records a redacted failure and schedules exponential retry, or moves the
// job to the dead list when its bounded attempt count is exhausted.
func (q *Queue) Fail(ctx context.Context, job Job, cause error) error {
	if cause == nil {
		return ErrInvalidJob
	}
	now := q.clk.Now()
	state := "retry"
	next := now.Add(Backoff(job.Attempts))
	if job.Attempts >= job.MaxAttempts {
		state = "dead"
		next = job.AvailableAt
	}
	detailRunes := []rune(secrets.Redact(cause.Error()))
	if len(detailRunes) > 2000 {
		detailRunes = detailRunes[:2000]
	}
	detail := string(detailRunes)
	command, err := q.q.Exec(ctx, `UPDATE background_jobs SET status=$3,available_at=$4,locked_by=NULL,lease_token=NULL,lease_until=NULL,last_error=$5,updated_at=$6 WHERE id=$1::uuid AND status='running' AND lease_token=$2::uuid`, job.ID, job.LeaseToken, state, next, detail, now)
	return leaseResult("fail", command.RowsAffected(), err)
}

// Extend moves the lease deadline for the current owner.
func (q *Queue) Extend(ctx context.Context, job Job, lease time.Duration) error {
	if lease < time.Second || lease > 24*time.Hour {
		return ErrInvalidJob
	}
	now := q.clk.Now()
	command, err := q.q.Exec(ctx, `UPDATE background_jobs SET lease_until=$3,updated_at=$4 WHERE id=$1::uuid AND status='running' AND lease_token=$2::uuid`, job.ID, job.LeaseToken, now.Add(lease), now)
	return leaseResult("extend", command.RowsAffected(), err)
}

// Dead returns the most recently failed jobs requiring operator review.
func (q *Queue) Dead(ctx context.Context, limit int) ([]Job, error) {
	if limit < 1 || limit > 500 {
		return nil, ErrInvalidJob
	}
	rows, err := q.q.Query(ctx, `SELECT id::text,job_type,payload,idempotency_key,status,attempts,max_attempts,available_at,COALESCE(locked_by,''),COALESCE(lease_token::text,''),COALESCE(lease_until,'epoch'::timestamptz),COALESCE(last_error,''),created_at FROM background_jobs WHERE status='dead' ORDER BY updated_at DESC LIMIT $1`, limit)
	if err != nil {
		return nil, fmt.Errorf("jobs: list dead letters: %w", err)
	}
	defer rows.Close()
	out := []Job{}
	for rows.Next() {
		job, err := scanJob(rows)
		if err != nil {
			return nil, fmt.Errorf("jobs: scan dead letter: %w", err)
		}
		out = append(out, job)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("jobs: read dead letters: %w", err)
	}
	return out, nil
}

// PruneCompleted removes completed scheduler records older than the retention
// boundary. Queued, running and dead jobs are preserved for retry or operator
// review; the scheduler uses time-bucketed idempotency keys, so expired keys
// cannot be re-enqueued by a current scheduling pass.
func (q *Queue) PruneCompleted(ctx context.Context, before time.Time) (int64, error) {
	if before.IsZero() {
		return 0, ErrInvalidJob
	}
	command, err := q.q.Exec(ctx, `DELETE FROM background_jobs WHERE status='completed' AND completed_at<$1`, before)
	if err != nil {
		return 0, fmt.Errorf("jobs: prune completed records: %w", err)
	}
	return command.RowsAffected(), nil
}

// RetryDead explicitly returns a dead-lettered job to the retry state.
// Automatic retries never make this transition after the attempt limit; an
// operator must inspect and request the replay.
func (q *Queue) RetryDead(ctx context.Context, id string) error {
	command, err := q.q.Exec(ctx, `UPDATE background_jobs SET status='retry',attempts=0,available_at=$2,updated_at=$2,completed_at=NULL WHERE id=$1::uuid AND status='dead'`, id, q.clk.Now())
	if err != nil {
		return fmt.Errorf("jobs: retry dead job: %w", err)
	}
	if command.RowsAffected() == 0 {
		return ErrNotDead
	}
	return nil
}

// Get returns a job by its identifier.
func (q *Queue) Get(ctx context.Context, id string) (Job, error) {
	return scanJob(q.q.QueryRow(ctx, `SELECT id::text,job_type,payload,idempotency_key,status,attempts,max_attempts,available_at,COALESCE(locked_by,''),COALESCE(lease_token::text,''),COALESCE(lease_until,'epoch'::timestamptz),COALESCE(last_error,''),created_at FROM background_jobs WHERE id=$1::uuid`, id))
}

// GetByIdempotencyKey returns the job associated with a producer idempotency key.
func (q *Queue) GetByIdempotencyKey(ctx context.Context, key string) (Job, error) {
	return scanJob(q.q.QueryRow(ctx, `SELECT id::text,job_type,payload,idempotency_key,status,attempts,max_attempts,available_at,COALESCE(locked_by,''),COALESCE(lease_token::text,''),COALESCE(lease_until,'epoch'::timestamptz),COALESCE(last_error,''),created_at FROM background_jobs WHERE idempotency_key=$1`, key))
}

type rowScanner interface{ Scan(dest ...any) error }

func scanJob(row rowScanner) (Job, error) {
	var job Job
	var payload []byte
	err := row.Scan(&job.ID, &job.Type, &payload, &job.IdempotencyKey, &job.Status, &job.Attempts, &job.MaxAttempts, &job.AvailableAt, &job.LockedBy, &job.LeaseToken, &job.LeaseUntil, &job.LastError, &job.CreatedAt)
	if err != nil {
		return Job{}, err
	}
	job.Payload = append(json.RawMessage(nil), payload...)
	return job, nil
}

func leaseResult(operation string, affected int64, err error) error {
	if err != nil {
		return fmt.Errorf("jobs: %s: %w", operation, err)
	}
	if affected == 0 {
		return ErrLeaseLost
	}
	return nil
}

// Backoff returns the bounded exponential delay for a failed attempt.
func Backoff(attempt int) time.Duration {
	if attempt < 1 {
		return time.Second
	}
	d := time.Second
	for i := 1; i < attempt && d < maxBackoff; i++ {
		d *= 2
	}
	if d > maxBackoff {
		return maxBackoff
	}
	return d
}
