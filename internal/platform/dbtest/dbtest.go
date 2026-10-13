// Package dbtest provides the disposable-database fixture integration tests
// share.
//
// Ownership: test infrastructure only. It owns no production behaviour.
//
// Why this exists as a package rather than copy-paste per module: every
// integration test in this repository must (a) run against a real PostgreSQL,
// (b) never be able to point at a shared or production database, and (c) roll
// back what it wrote so tests do not interfere with each other. Encoding those
// three in one place means a new module cannot get them wrong.
//
// (b) is one rule with migrate.IsDisposable rather than a second copy: a test
// may only run against a scratch database on this machine.
package dbtest

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/migrate"
)

// Fixture is a migrated, disposable database shared by the tests in one process.
type Fixture struct {
	Pool *pgxpool.Pool
	DB   *db.DB
	// URL of the database under test, for child processes.
	URL string
}

var (
	migrateOnce  sync.Mutex
	migratedURLs = map[string]bool{}
)

// SkipUnlessIntegration skips the caller unless INTEGRATION=1.
//
// Unit test runs must not require a database; integration runs must not be
// possible without one, so the flag is opt-in and the URL is mandatory.
func SkipUnlessIntegration(t *testing.T) {
	t.Helper()
	if os.Getenv("INTEGRATION") != "1" {
		t.Skip("integration test: set INTEGRATION=1 and TEST_DATABASE_URL")
	}
}

// New connects to TEST_DATABASE_URL, applies pending migrations once per
// database for this process, and returns a fixture bound to t.
func New(t *testing.T) *Fixture {
	t.Helper()
	SkipUnlessIntegration(t)

	raw := os.Getenv("TEST_DATABASE_URL")
	if raw == "" {
		t.Fatal("TEST_DATABASE_URL is required when INTEGRATION=1")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, raw)
	if err != nil {
		t.Fatalf("connect test database: %v", err)
	}
	// The guardrail that makes `make test-integration` safe to run on a
	// workstation is the same one `make migrate-clean` uses, and it reads the
	// pool's own connection config rather than the URL text: what matters is the
	// database the driver actually resolved, which is not always what a URL
	// looks like it says.
	if cc := pool.Config().ConnConfig; !migrate.IsDisposable(cc.Database, cc.Host) {
		pool.Close()
		t.Fatalf("refusing to run integration tests against database %q on host %q: the name must end in %s and the host must be this machine",
			cc.Database, cc.Host, strings.Join(migrate.DisposableSuffixes(), ", "))
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		t.Fatalf("ping test database: %v", err)
	}

	migrateOnce.Lock()
	defer migrateOnce.Unlock()
	if !migratedURLs[raw] {
		runner := migrate.NewRunner(pool, MigrationsDir(t), nil)
		if _, err := runner.Up(ctx, 0); err != nil {
			pool.Close()
			t.Fatalf("apply migrations: %v", err)
		}
		migratedURLs[raw] = true
	}

	t.Cleanup(pool.Close)
	return &Fixture{Pool: pool, DB: db.FromPool(pool), URL: raw}
}

// MigrationsDir resolves the migrations directory, honouring MIGRATIONS_DIR for
// callers that run tests from an unusual working directory.
func MigrationsDir(t *testing.T) string {
	t.Helper()
	if dir := os.Getenv("MIGRATIONS_DIR"); dir != "" {
		return dir
	}
	return FindUp(t, "migrations")
}

// FindUp walks up from the current directory looking for a subdirectory.
func FindUp(t *testing.T, target string) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for i := 0; i < 8; i++ {
		candidate := dir + "/" + target
		if st, err := os.Stat(candidate); err == nil && st.IsDir() {
			return candidate
		}
		parent := dir[:strings.LastIndex(dir, "/")]
		if parent == "" || parent == dir {
			break
		}
		dir = parent
	}
	t.Fatalf("could not find %q above %s", target, dir)
	return ""
}

// Tx gives the test a transaction that is always rolled back, so writes do not
// outlive the test. It is a Querier, so repositories take it unchanged.
func (f *Fixture) Tx(t *testing.T) (context.Context, db.Querier) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	tx, err := f.Pool.Begin(ctx)
	if err != nil {
		cancel()
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() {
		// The rollback of an already-closed transaction is not a test failure;
		// the assertion that matters is that nothing was committed.
		_ = tx.Rollback(context.WithoutCancel(ctx))
		cancel()
	})
	return ctx, tx
}

// Exec runs a statement on the pool and fails the test on error.
func (f *Fixture) Exec(t *testing.T, ctx context.Context, sql string, args ...any) {
	t.Helper()
	if _, err := f.Pool.Exec(ctx, sql, args...); err != nil {
		t.Fatalf("exec: %v\nsql: %s", err, sql)
	}
}

// Count returns the row count of a table, for assertions about cleanup.
func (f *Fixture) Count(t *testing.T, ctx context.Context, table string) int {
	t.Helper()
	var n int
	if err := f.Pool.QueryRow(ctx, "SELECT count(*) FROM "+pgx.Identifier{table}.Sanitize()).Scan(&n); err != nil {
		t.Fatalf("count %s: %v", table, err)
	}
	return n
}

// IsPgUniqueViolation reports a unique-constraint failure, the expected signal
// in tests that assert duplicate protection.
func IsPgUniqueViolation(err error) bool { return isCode(err, "23505") }

// IsPgCheckViolation reports a CHECK constraint failure.
func IsPgCheckViolation(err error) bool { return isCode(err, "23514") }

// IsPgForeignKeyViolation reports a referential-integrity failure.
func IsPgForeignKeyViolation(err error) bool { return isCode(err, "23503") }

func isCode(err error, code string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == code
}
