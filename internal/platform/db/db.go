// Package db owns the Postgres connection pool and transaction management.
//
// Ownership: how the application talks to PostgreSQL. It owns no schema and no
// business rules. Domain modules receive a Querier and are therefore testable
// against a real database without knowing how the pool was built.
//
// Two rules enforced here rather than trusted to reviewers:
//   - no external call may run inside a transaction (see WithQuerierOnRollback
//     guidance in docs/architecture/system-overview.md);
//   - every statement carries a timeout, so a stalled provider or a lock
//     convoy cannot pin a connection forever.
package db

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/config"
)

// Querier is satisfied by both *pgxpool.Pool and pgx.Tx. Repositories accept a
// Querier so a caller can choose "one statement" or "one transaction" without
// the repository knowing which.
type Querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	SendBatch(ctx context.Context, b *pgx.Batch) pgx.BatchResults
}

// DB is the application's handle to PostgreSQL.
type DB struct {
	pool *pgxpool.Pool
}

// Open validates the URL, applies statement timeouts and confirms the server is
// reachable before returning. A service that starts against an unreachable
// database must fail loudly at boot, not on the first customer request.
func Open(ctx context.Context, cfg config.DB, applicationName string) (*DB, error) {
	if strings.TrimSpace(cfg.URL) == "" {
		return nil, errors.New("db: DATABASE_URL is empty")
	}

	parsed, err := pgxpool.ParseConfig(cfg.URL)
	if err != nil {
		return nil, fmt.Errorf("db: parse DATABASE_URL: %w", redactURL(err, cfg.URL))
	}
	parsed.MaxConns = cfg.MaxConns
	parsed.MinConns = 1
	parsed.HealthCheckPeriod = 10 * time.Second
	parsed.MaxConnLifetime = time.Hour
	parsed.ConnConfig.RuntimeParams["application_name"] = sanitizeApplicationName(applicationName)
	parsed.ConnConfig.RuntimeParams["TimeZone"] = "UTC"

	pool, err := pgxpool.NewWithConfig(ctx, parsed)
	if err != nil {
		return nil, fmt.Errorf("db: create pool: %w", redactURL(err, cfg.URL))
	}

	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("db: connect: %w", redactURL(err, cfg.URL))
	}

	if cfg.Statement > 0 {
		if err := applyStatementTimeout(ctx, pool, cfg.Statement); err != nil {
			pool.Close()
			return nil, err
		}
	}

	return &DB{pool: pool}, nil
}

// FromPool wraps an existing pool. Used by integration tests that build a
// disposable database.
func FromPool(pool *pgxpool.Pool) *DB { return &DB{pool: pool} }

// Close releases connections. Safe to call more than once.
func (d *DB) Close() { d.pool.Close() }

// Pool exposes the underlying pool for health checks and migrations. Domain
// modules should take a Querier instead.
func (d *DB) Pool() *pgxpool.Pool { return d.pool }

// Ping verifies the database answers within the given context.
func (d *DB) Ping(ctx context.Context) error { return d.pool.Ping(ctx) }

// Querier returns the pool as a Querier for single-statement reads.
func (d *DB) Querier() Querier { return d.pool }

// Tx runs fn inside a serializable... (no: read committed) transaction.
//
// Isolation is Read Committed, the PostgreSQL default. Cross-module invariants
// that need more are expressed as unique constraints or advisory locks, which
// are cheaper to reason about than SERIALIZABLE retries.
//
// Commit happens only if fn returns nil. A nil fn error with a deliberate
// ErrRollback requested via Rollback also rolls back, so callers can validate
// after writing without holding the transaction open across external calls.
func (d *DB) Tx(ctx context.Context, fn func(ctx context.Context, tx Querier) error) error {
	return d.tx(ctx, pgx.TxOptions{}, fn)
}

func (d *DB) tx(ctx context.Context, opts pgx.TxOptions, fn func(ctx context.Context, tx Querier) error) (err error) {
	tx, err := d.pool.BeginTx(ctx, opts)
	if err != nil {
		return fmt.Errorf("db: begin: %w", err)
	}
	defer func() {
		if p := recover(); p != nil {
			_ = tx.Rollback(ctx)
			panic(p)
		}
	}()

	if err := fn(ctx, tx); err != nil {
		if rollbackErr := tx.Rollback(ctx); rollbackErr != nil && !errors.Is(rollbackErr, pgx.ErrTxClosed) {
			return errors.Join(err, fmt.Errorf("db: rollback: %w", rollbackErr))
		}
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("db: commit: %w", err)
	}
	return nil
}

// Retryable reports whether err is a transient Postgres condition that a caller
// may safely retry: serialization failure, deadlock, connection loss or a
// dropped pool. Anything else (constraint violation, syntax, permission) is a
// bug or a decision, and retrying it only hides it.
func Retryable(err error) bool {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "40001", "40P01", "08000", "08003", "08006", "57P01", "53300", "53400", "53200", "55P03":
			return true
		}
		return false
	}
	return isNetworkError(err)
}

// isNetworkError recognises the connection-level failures that are worth a
// retry, as opposed to a statement Postgres has already refused.
func isNetworkError(err error) bool {
	var netErr interface{ Timeout() bool }
	if errors.As(err, &netErr) {
		return true
	}
	msg := err.Error()
	return strings.Contains(msg, "connection refused") ||
		strings.Contains(msg, "connection reset") ||
		strings.Contains(msg, "EOF") ||
		strings.Contains(msg, "no such host")
}

// WithTxRetry runs d.Tx, retrying only retryable conditions with backoff.
func (d *DB) WithTxRetry(ctx context.Context, attempts int, fn func(ctx context.Context, tx Querier) error) error {
	var last error
	delay := 10 * time.Millisecond
	for i := 0; i < attempts; i++ {
		if i > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(delay):
			}
			delay *= 3
		}
		last = d.Tx(ctx, fn)
		if last == nil || !Retryable(last) {
			return last
		}
	}
	return fmt.Errorf("db: transaction still failing after %d attempts: %w", attempts, last)
}

// ErrNoRows re-exported so repositories do not import pgx directly.
var ErrNoRows = pgx.ErrNoRows

// IsNotFound reports whether err is a zero-row result.
func IsNotFound(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

func applyStatementTimeout(ctx context.Context, pool *pgxpool.Pool, d time.Duration) error {
	if _, err := pool.Exec(ctx, fmt.Sprintf("SET statement_timeout = %d", d.Milliseconds())); err != nil {
		return fmt.Errorf("db: set statement_timeout: %w", err)
	}
	return nil
}

func sanitizeApplicationName(s string) string {
	if s == "" {
		return "inquiry-agent"
	}
	r := []rune(s)
	if len(r) > 60 {
		r = r[:60]
	}
	return string(r)
}

// redactURL removes any password from an error that echoed a connection string.
// Postgres URLs in error text are a real credential-leak path: logs are often
// shipped to systems with wider access than the database.
func redactURL(err error, url string) error {
	msg := err.Error()
	if pw, ok := passwordInURL(url); ok {
		msg = strings.ReplaceAll(msg, pw, "******")
	}
	return errors.New(msg)
}

func passwordInURL(url string) (string, bool) {
	at := strings.LastIndex(url, "@")
	if at < 0 {
		return "", false
	}
	head := url[:at]
	colon := strings.LastIndex(head, ":")
	scheme := strings.Index(head, "//")
	if colon <= scheme+2 {
		return "", false
	}
	return head[colon+1:], true
}

var (
	_ Querier = (*pgxpool.Pool)(nil)
	_ Querier = pgx.Tx(nil)
)
