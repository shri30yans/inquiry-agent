// Package db owns the Postgres connection pool and transaction management.
//
// Ownership: how the application talks to PostgreSQL. It owns no schema and no
// business rules. Domain modules receive a Querier and are therefore testable
// against a real database without knowing how the pool was built.
//
// Two rules enforced here rather than trusted to reviewers:
//   - a transaction is a function call, so nothing can hold one open across an
//     external call by accident (see docs/architecture/system-overview.md);
//   - every statement carries a timeout, so a stalled provider or a lock
//     convoy cannot pin a connection forever.
package db

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/config"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/secrets"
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

// Open validates the URL, applies per-connection settings and confirms the
// server is reachable before returning. A service that starts against an
// unreachable database must fail loudly at boot, not on the first customer
// request.
func Open(ctx context.Context, cfg config.DB, applicationName string) (*DB, error) {
	if strings.TrimSpace(cfg.URL) == "" {
		return nil, errors.New("db: DATABASE_URL is empty")
	}

	parsed, err := pgxpool.ParseConfig(cfg.URL)
	if err != nil {
		return nil, fmt.Errorf("db: parse DATABASE_URL: %w", redacted(err))
	}
	parsed.MaxConns = cfg.MaxConns
	parsed.MinConns = 1
	parsed.HealthCheckPeriod = 10 * time.Second
	parsed.MaxConnLifetime = time.Hour
	parsed.ConnConfig.RuntimeParams["application_name"] = sanitizeApplicationName(applicationName)
	parsed.ConnConfig.RuntimeParams["TimeZone"] = "UTC"
	// RuntimeParams, not a one-off SET: a SET issued through the pool applies to
	// whichever single connection it happens to check out, leaving the rest of
	// the pool with no statement timeout. Every connection opened from here
	// inherits these parameters instead.
	if cfg.Statement > 0 {
		parsed.ConnConfig.RuntimeParams["statement_timeout"] = strconv.FormatInt(cfg.Statement.Milliseconds(), 10)
	}

	pool, err := pgxpool.NewWithConfig(ctx, parsed)
	if err != nil {
		return nil, fmt.Errorf("db: create pool: %w", redacted(err))
	}

	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("db: connect: %w", redacted(err))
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

// Tx runs fn inside one Read Committed transaction and commits only if fn
// returns nil. Isolation is the PostgreSQL default on purpose: cross-module
// invariants that need more are expressed as unique constraints or advisory
// locks, which are cheaper to reason about than SERIALIZABLE retries.
//
// fn receives the transaction as a Querier, so a repository cannot be handed a
// pool and quietly write outside the caller's transaction boundary.
func (d *DB) Tx(ctx context.Context, fn func(ctx context.Context, tx Querier) error) (err error) {
	tx, err := d.pool.BeginTx(ctx, pgx.TxOptions{})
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

// retryableSQLStates are the PostgreSQL conditions a caller may try again.
// Anything absent from this table (constraint violation, syntax error, missing
// permission, ambiguous statement) is a bug or a decision, and retrying it only
// hides it. Named here rather than inlined so the next reader can tell whether
// a code was left out on purpose.
var retryableSQLStates = map[string]string{
	"40001": "serialization_failure",
	"40P01": "deadlock_detected",
	"08000": "exception_on_connection",
	"08003": "connection_does_not_exist",
	"08006": "connection_failure",
	"57P01": "admin_shutdown",
	"53300": "too_many_connections",
	"53400": "configuration_limit_exceeded",
	"53200": "out_of_memory",      // a memory spike is transient by nature
	"55P03": "lock_not_available", // only when wait_timeout/nowait fired
}

// Retryable reports whether err is a transient Postgres condition that a caller
// may safely retry: serialization failure, deadlock, connection loss or a
// dropped pool.
func Retryable(err error) bool {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		_, ok := retryableSQLStates[pgErr.Code]
		return ok
	}
	return isTransientConnection(err)
}

// isTransientConnection recognises the connection-level failures worth a retry,
// as opposed to a statement PostgreSQL has already refused.
//
// It matches types, not message text: string comparison here would silently
// stop working the day a dependency rewords an error, and a retry classifier
// that quietly returns false turns a transient outage into permanent data loss
// in a job queue.
func isTransientConnection(err error) bool {
	// First and explicit: a caller that cancelled on purpose is not an outage.
	// Retrying abandoned work keeps hammering the database after the requester
	// has moved on, and the ctx is already dead so the retry fails anyway.
	if errors.Is(err, context.Canceled) {
		return false
	}
	if errors.Is(err, pgconn.ErrConnClosed) ||
		errors.Is(err, io.EOF) ||
		errors.Is(err, io.ErrUnexpectedEOF) ||
		errors.Is(err, syscall.ECONNRESET) ||
		errors.Is(err, syscall.EPIPE) ||
		errors.Is(err, syscall.ECONNREFUSED) {
		return true
	}
	var connectErr *pgconn.ConnectError
	if errors.As(err, &connectErr) {
		return true
	}
	// net.Error covers DNS failures, timeouts and socket errors alike.
	// context.DeadlineExceeded satisfies this interface, so a statement that ran
	// out of its own timeout classifies as transient and is retried.
	var netErr net.Error
	return errors.As(err, &netErr)
}

// ErrNoRows re-exported so repositories do not import pgx directly.
var ErrNoRows = pgx.ErrNoRows

// IsNotFound reports whether err is a zero-row result.
func IsNotFound(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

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

// redacted strips secret material from a driver error before it can reach a log
// or an API response. Postgres URLs are a real credential-leak path: error text
// often echoes the connection string, and logs ship to systems with wider
// access than the database. The rule lives in one place (secrets.Redact) rather
// than being re-implemented per caller.
func redacted(err error) error { return errors.New(secrets.Redact(err.Error())) }

var (
	_ Querier = (*pgxpool.Pool)(nil)
	_ Querier = pgx.Tx(nil)
)
