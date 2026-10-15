// Package migrate applies versioned SQL migrations.
//
// Ownership: schema versioning and application order. It owns no schema
// content — the SQL files in /migrations are the single source of truth.
//
// Why hand-rolled instead of golang-migrate: the runner needs a small set of
// decisions that are not configurable in a generic tool — a lock held on one
// connection across a whole run, per-file transactions, checksum drift
// detection, and a refusal to destroy anything but a disposable database.
// Adding a dependency with a CLI and a binary to get them is not justified. It
// is exercised by integration tests against a real server.
package migrate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Migration is one versioned SQL file pair.
type Migration struct {
	Version int
	Name    string
	Up      string
	Down    string
	Hash    string
}

// File names look like 0001_identity.sql and 0001_identity.down.sql. A file
// without a .down.sql sibling is irreversible and says so in Status output.
const (
	upSuffix   = ".sql"
	downSuffix = ".down.sql"
	lockKey    = int64(0x1A2B3C4D5E6F7A8B)
	tableDDL   = `CREATE TABLE IF NOT EXISTS schema_migrations (
	version     integer PRIMARY KEY,
	name        text        NOT NULL,
	checksum    text        NOT NULL,
	applied_at  timestamptz NOT NULL DEFAULT now(),
	duration_ms integer     NOT NULL
)`
)

// Load reads and pairs migration files from dir, sorted by version.
func Load(dir string) ([]Migration, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("migrate: read %s: %w", dir, err)
	}

	byVersion := map[int]*Migration{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), upSuffix) || !hasVersionPrefix(e.Name()) {
			continue
		}
		name := e.Name()
		isDown := strings.HasSuffix(name, downSuffix)
		base := strings.TrimSuffix(strings.TrimSuffix(name, downSuffix), upSuffix)
		digits, label, ok := strings.Cut(base, "_")
		if !ok || label == "" {
			return nil, fmt.Errorf("migrate: %s must be named NNNN_name.sql, it has no migration name", name)
		}
		v, err := versionOf(digits)
		if err != nil {
			return nil, fmt.Errorf("migrate: %s: %w", name, err)
		}
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil, fmt.Errorf("migrate: read %s: %w", name, err)
		}

		m := byVersion[v]
		if m == nil {
			m = &Migration{Version: v, Name: label}
			byVersion[v] = m
		}
		if isDown {
			if m.Down != "" {
				return nil, fmt.Errorf("migrate: duplicate down file for version %d", v)
			}
			m.Down = string(raw)
			continue
		}
		if m.Up != "" {
			return nil, fmt.Errorf("migrate: duplicate up file for version %d", v)
		}
		m.Up = string(raw)
		m.Hash = checksum(raw)
	}

	out := make([]Migration, 0, len(byVersion))
	for _, m := range byVersion {
		if m.Up == "" {
			return nil, fmt.Errorf("migrate: version %d has a down file but no up file", m.Version)
		}
		out = append(out, *m)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Version < out[j].Version })
	if err := verifyContiguous(out); err != nil {
		return nil, err
	}
	return out, nil
}

func verifyContiguous(ms []Migration) error {
	for i, m := range ms {
		if m.Version != i+1 {
			return fmt.Errorf("migrate: versions must start at 1 and be contiguous, found %d at position %d (gap or rename?)", m.Version, i+1)
		}
		for _, body := range []struct {
			stage string
			text  string
		}{{"up", m.Up}, {"down", m.Down}} {
			upper := strings.ToUpper(body.text)
			// Destroying databases or schemas belongs to the operator running
			// `toolkit migrate clean-replay`, never to a file that can be
			// applied to production by accident.
			if strings.Contains(upper, "CREATE DATABASE") || strings.Contains(upper, "DROP DATABASE") ||
				strings.Contains(upper, "DROP SCHEMA") {
				return fmt.Errorf("migrate: version %d (%s) %s file contains a statement that destroys a database or schema", m.Version, m.Name, body.stage)
			}
		}
	}
	return nil
}

func hasVersionPrefix(name string) bool {
	if len(name) < 5 {
		return false
	}
	for _, r := range name[:4] {
		if r < '0' || r > '9' {
			return false
		}
	}
	return name[4] == '_'
}

func versionOf(digits string) (int, error) {
	if len(digits) != 4 {
		return 0, fmt.Errorf("%q is not a four digit version", digits)
	}
	var v int
	if _, err := fmt.Sscanf(digits, "%04d", &v); err != nil {
		return 0, fmt.Errorf("%q is not a four digit version: %w", digits, err)
	}
	if v == 0 {
		return 0, fmt.Errorf("%q has a zero version", digits)
	}
	return v, nil
}

func checksum(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// Runner applies migrations against a pool.
type Runner struct {
	pool *pgxpool.Pool
	dir  string
	logf func(format string, args ...any)
}

// conn is the subset of a single PostgreSQL connection the runner needs. Both
// *pgxpool.Conn and *pgxpool.Pool satisfy it, which is exactly why the lock
// handling below insists on the former.
type conn interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	BeginTx(ctx context.Context, opts pgx.TxOptions) (pgx.Tx, error)
}

// NewRunner constructs a Runner. logf may be nil.
func NewRunner(pool *pgxpool.Pool, dir string, logf func(string, ...any)) *Runner {
	if logf == nil {
		logf = func(string, ...any) {}
	}
	return &Runner{pool: pool, dir: dir, logf: logf}
}

// withLock serialises every schema change against every other runner.
//
// The lock is held on one dedicated connection for the whole call. Two things
// go wrong otherwise: a pooled Exec can take pg_advisory_lock on one connection
// and release it on another (leaking the lock until that connection is closed),
// and reading the applied set before taking the lock lets two runners both see
// the same pending migration and both try to apply it.
func (r *Runner) withLock(ctx context.Context, fn func(context.Context, conn) error) error {
	c, err := r.pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("migrate: acquire connection: %w", err)
	}
	defer c.Release()

	if _, err := c.Exec(ctx, "SELECT pg_advisory_lock($1)", lockKey); err != nil {
		return fmt.Errorf("migrate: advisory lock: %w", err)
	}
	defer func() {
		// Unlock on the same connection even when the caller's context expired;
		// Release() below cannot return a connection holding a session lock.
		_, _ = c.Exec(context.WithoutCancel(ctx), "SELECT pg_advisory_unlock($1)", lockKey)
	}()
	return fn(ctx, c)
}

// Up applies pending migrations. stopAt <= 0 means all. Each migration is its
// own transaction, so PostgreSQL discards everything a failed file changed.
func (r *Runner) Up(ctx context.Context, stopAt int) ([]Migration, error) {
	var applied []Migration
	err := r.withLock(ctx, func(ctx context.Context, c conn) error {
		var err error
		applied, err = r.up(ctx, c, stopAt)
		return err
	})
	return applied, err
}

func (r *Runner) up(ctx context.Context, c conn, stopAt int) ([]Migration, error) {
	ms, err := Load(r.dir)
	if err != nil {
		return nil, err
	}
	if err := ensureTable(ctx, c); err != nil {
		return nil, err
	}

	appliedSet, hashes, err := readApplied(ctx, c)
	if err != nil {
		return nil, err
	}

	var done []Migration
	for _, m := range ms {
		if appliedSet[m.Version] {
			// An applied migration whose file changed since is a deployment
			// lie: the database does not contain what the repository says it
			// does. Refuse rather than guess.
			if h, ok := hashes[m.Version]; ok && h != m.Hash {
				return done, fmt.Errorf("migrate: version %d (%s) changed after being applied; restore the file or add a new migration", m.Version, m.Name)
			}
			continue
		}
		if stopAt > 0 && m.Version > stopAt {
			break
		}
		start := time.Now()
		if err := applyOne(ctx, c, m); err != nil {
			return done, fmt.Errorf("migrate: apply %04d_%s: %w", m.Version, m.Name, err)
		}
		ms := time.Since(start).Milliseconds()
		r.logf("migrated %04d_%s in %dms", m.Version, m.Name, ms)
		done = append(done, m)
	}
	return done, nil
}

func applyOne(ctx context.Context, c conn, m Migration) error {
	start := time.Now()
	tx, err := c.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, m.Up); err != nil {
		return err
	}
	// The migration and its ledger entry are one commit. Recording after
	// committing DDL leaves an unrecoverable gap on process or INSERT failure.
	if err := record(ctx, tx, m, int(time.Since(start).Milliseconds())); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func record(ctx context.Context, c interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}, m Migration, durationMs int) error {
	// A plain INSERT: the run holds the migration lock, so a conflict means the
	// runner is applying the same version twice, which is a bug to surface
	// rather than a state to quietly overwrite.
	_, err := c.Exec(ctx,
		`INSERT INTO schema_migrations (version, name, checksum, duration_ms)
		 VALUES ($1, $2, $3, $4)`,
		m.Version, m.Name, m.Hash, durationMs)
	if err != nil {
		return fmt.Errorf("migrate: record %04d: %w", m.Version, err)
	}
	return nil
}

// Down rolls back applied migrations, newest first, until count is reached.
// A migration without a down file stops the rollback rather than being skipped.
func (r *Runner) Down(ctx context.Context, count int) ([]string, error) {
	var rolled []string
	err := r.withLock(ctx, func(ctx context.Context, c conn) error {
		var err error
		rolled, err = r.down(ctx, c, count)
		return err
	})
	return rolled, err
}

func (r *Runner) down(ctx context.Context, c conn, count int) ([]string, error) {
	ms, err := Load(r.dir)
	if err != nil {
		return nil, err
	}
	appliedSet, _, err := readApplied(ctx, c)
	if err != nil {
		return nil, err
	}
	if count <= 0 {
		count = len(appliedSet)
	}

	var rolled []string
	for i := len(ms) - 1; i >= 0 && len(rolled) < count; i-- {
		m := ms[i]
		if !appliedSet[m.Version] {
			continue
		}
		if strings.TrimSpace(m.Down) == "" {
			return rolled, fmt.Errorf("migrate: version %d (%s) has no %04d_%s%s and cannot be rolled back",
				m.Version, m.Name, m.Version, m.Name, downSuffix)
		}
		tx, err := c.BeginTx(ctx, pgx.TxOptions{})
		if err != nil {
			return rolled, err
		}
		if _, err := tx.Exec(ctx, m.Down); err != nil {
			_ = tx.Rollback(ctx)
			return rolled, fmt.Errorf("migrate: rollback %04d_%s: %w", m.Version, m.Name, err)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM schema_migrations WHERE version = $1`, m.Version); err != nil {
			_ = tx.Rollback(ctx)
			return rolled, err
		}
		if err := tx.Commit(ctx); err != nil {
			return rolled, err
		}
		r.logf("rolled back %04d_%s", m.Version, m.Name)
		rolled = append(rolled, fmt.Sprintf("%04d_%s", m.Version, m.Name))
	}
	return rolled, nil
}

// Status reports per-migration state for humans and CI logs.
type Status struct {
	Version    int
	Name       string
	Applied    bool
	Checksum   string
	Drifted    bool
	Reversible bool
}

func (r *Runner) Status(ctx context.Context) ([]Status, error) {
	ms, err := Load(r.dir)
	if err != nil {
		return nil, err
	}
	appliedSet, hashes, err := readApplied(ctx, r.pool)
	if err != nil {
		return nil, err
	}
	out := make([]Status, 0, len(ms))
	for _, m := range ms {
		st := Status{Version: m.Version, Name: m.Name, Applied: appliedSet[m.Version], Reversible: strings.TrimSpace(m.Down) != ""}
		if st.Applied {
			st.Checksum = hashes[m.Version]
			st.Drifted = st.Checksum != m.Hash
		}
		out = append(out, st)
	}
	return out, nil
}

func ensureTable(ctx context.Context, c conn) error {
	_, err := c.Exec(ctx, tableDDL)
	return err
}

func readApplied(ctx context.Context, q conn) (map[int]bool, map[int]string, error) {
	var exists bool
	if err := q.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM information_schema.tables WHERE table_schema = 'public' AND table_name = 'schema_migrations')`,
	).Scan(&exists); err != nil {
		return nil, nil, err
	}
	appliedSet := map[int]bool{}
	hashes := map[int]string{}
	if !exists {
		return appliedSet, hashes, nil
	}
	rows, err := q.Query(ctx, `SELECT version, checksum FROM schema_migrations ORDER BY version`)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var v int
		var h string
		if err := rows.Scan(&v, &h); err != nil {
			return nil, nil, err
		}
		appliedSet[v] = true
		hashes[v] = h
	}
	return appliedSet, hashes, rows.Err()
}

// ErrNotDevelopmentDatabase guards the destructive helper.
var ErrNotDevelopmentDatabase = errors.New("migrate: refusing to destroy a database that is not a scratch database on this machine")

// DestroyAndReplay drops the public schema and re-applies every migration, so
// `make migrate-clean` and the CI replay check prove the migrations work from
// nothing. It only runs against a database IsDisposable accepts, because the
// safety has to live in code rather than in a warning to the operator.
//
// The name and host come from the pool's own connection config, not from
// re-parsing a URL, so the values checked are the ones actually connected to.
func (r *Runner) DestroyAndReplay(ctx context.Context, allowDestructive bool) error {
	if !allowDestructive {
		return errors.New("migrate: clean-replay requires ALLOW_DESTRUCTIVE_MIGRATIONS=true")
	}
	cc := r.pool.Config().ConnConfig
	if !IsDisposable(cc.Database, cc.Host) {
		return fmt.Errorf("%w: database %q on %q", ErrNotDevelopmentDatabase, cc.Database, cc.Host)
	}
	return r.withLock(ctx, func(ctx context.Context, c conn) error {
		tx, err := c.BeginTx(ctx, pgx.TxOptions{})
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback(ctx) }()
		if _, err := tx.Exec(ctx, "DROP SCHEMA public CASCADE; CREATE SCHEMA public;"); err != nil {
			return err
		}
		if err := tx.Commit(ctx); err != nil {
			return err
		}
		_, err = r.up(ctx, c, 0)
		return err
	})
}

// DisposableSuffixes returns the database-name suffixes that mark a database as
// scratch. A fresh slice each call so no caller can mutate the rule.
func DisposableSuffixes() []string {
	return []string{"_test", "_dev", "_local", "_integration", "_ci"}
}

// IsDisposable reports whether a (database, host) pair names a scratch
// database: safe for DestroyAndReplay to drop and safe for integration tests to
// write to.
//
// It is exported because dbtest enforces exactly this rule against exactly this
// input (a pool's own connection config). Two copies of a destructive-action
// guard is one too many: they drift, and the weaker one wins.
//
// host must be a loopback name or a Unix socket directory — when a URL carries
// no host, pgx reports the socket path in Host, and a socket only exists on
// this machine. An unknown or empty host is refused rather than assumed local:
// a guard that fails open protects nothing.
func IsDisposable(dbName, host string) bool {
	if !isLocalHost(host) {
		return false
	}
	for _, s := range DisposableSuffixes() {
		if strings.HasSuffix(dbName, s) {
			return true
		}
	}
	return false
}

// isLocalHost reports whether host addresses PostgreSQL on this machine.
func isLocalHost(host string) bool {
	switch host {
	case "localhost", "127.0.0.1", "::1":
		return true
	}
	return strings.HasPrefix(host, "/")
}
