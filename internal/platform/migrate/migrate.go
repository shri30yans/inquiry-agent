// Package migrate applies versioned SQL migrations.
//
// Ownership: schema versioning and application order. It owns no schema
// content — the SQL files in /migrations are the single source of truth.
//
// Why hand-rolled instead of golang-migrate: the runner needs nine decisions
// (advisory lock, per-file transaction, checksum drift detection, refusal to
// destroy anything but a development database) and adding a dependency with a
// CLI and a binary to get them is not justified. It is exercised by integration
// tests against a real server.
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
		if base == "" {
			return nil, fmt.Errorf("migrate: %s has no migration name", name)
		}
		v, err := versionOf(base)
		if err != nil {
			return nil, fmt.Errorf("migrate: %s: %w", name, err)
		}
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil, fmt.Errorf("migrate: read %s: %w", name, err)
		}

		m := byVersion[v]
		if m == nil {
			m = &Migration{Version: v, Name: strings.SplitN(base, "_", 2)[1]}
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
		if strings.Contains(m.Up, "DATABASE ") || strings.Contains(strings.ToUpper(m.Up), "DROP SCHEMA") {
			return fmt.Errorf("migrate: version %d contains a destructive statement that must not ship in a migration", m.Version)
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

func versionOf(base string) (int, error) {
	if !strings.Contains(base, "_") {
		return 0, fmt.Errorf("%q must be named NNNN_name.sql", base)
	}
	var v int
	if _, err := fmt.Sscanf(base[:4], "%04d", &v); err != nil {
		return 0, err
	}
	if v == 0 {
		return 0, fmt.Errorf("%q has a zero version", base)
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

// NewRunner constructs a Runner. logf may be nil.
func NewRunner(pool *pgxpool.Pool, dir string, logf func(string, ...any)) *Runner {
	if logf == nil {
		logf = func(string, ...any) {}
	}
	return &Runner{pool: pool, dir: dir, logf: logf}
}

// Up applies pending migrations. stopAt <= 0 means all.
//
// Each migration runs in its own transaction while holding a transaction-level
// advisory lock, so two API pods booting at once cannot interleave DDL.
func (r *Runner) Up(ctx context.Context, stopAt int) (applied []Migration, err error) {
	ms, err := Load(r.dir)
	if err != nil {
		return nil, err
	}
	if err := r.ensureTable(ctx); err != nil {
		return nil, err
	}

	appliedSet, hashes, err := r.applied(ctx)
	if err != nil {
		return nil, err
	}

	for _, m := range ms {
		if appliedSet[m.Version] {
			// An applied migration whose file changed since is a deployment
			// lie: the database does not contain what the repository says it
			// does. Refuse rather than guess.
			if h, ok := hashes[m.Version]; ok && h != m.Hash {
				return applied, fmt.Errorf("migrate: version %d (%s) changed after being applied; restore the file or add a new migration", m.Version, m.Name)
			}
			continue
		}
		if stopAt > 0 && m.Version > stopAt {
			break
		}
		start := time.Now()
		if err := r.applyOne(ctx, m); err != nil {
			return applied, fmt.Errorf("migrate: apply %04d_%s: %w", m.Version, m.Name, err)
		}
		ms := time.Since(start).Milliseconds()
		if err := r.record(ctx, m, int(ms)); err != nil {
			return applied, err
		}
		r.logf("migrated %04d_%s in %dms", m.Version, m.Name, ms)
		applied = append(applied, m)
	}
	return applied, nil
}

func (r *Runner) applyOne(ctx context.Context, m Migration) error {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", lockKey); err != nil {
		return fmt.Errorf("advisory lock: %w", err)
	}
	// A migration that aborts the transaction leaves nothing half-applied,
	// because PostgreSQL discards all statements on error.
	if _, err := tx.Exec(ctx, m.Up); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *Runner) record(ctx context.Context, m Migration, durationMs int) error {
	_, err := r.pool.Exec(ctx,
		`INSERT INTO schema_migrations (version, name, checksum, duration_ms)
		 VALUES ($1, $2, $3, $4)
		 ON CONFLICT (version) DO UPDATE SET checksum = EXCLUDED.checksum, applied_at = now()`,
		m.Version, m.Name, m.Hash, durationMs)
	if err != nil {
		return fmt.Errorf("migrate: record %04d: %w", m.Version, err)
	}
	return nil
}

// Down rolls back applied migrations, newest first, until count is reached.
// A migration without a down file stops the rollback rather than being skipped.
func (r *Runner) Down(ctx context.Context, count int) (rolled []string, err error) {
	ms, err := Load(r.dir)
	if err != nil {
		return nil, err
	}
	appliedSet, _, err := r.applied(ctx)
	if err != nil {
		return nil, err
	}
	if count <= 0 {
		count = len(appliedSet)
	}

	for i := len(ms) - 1; i >= 0 && len(rolled) < count; i-- {
		m := ms[i]
		if !appliedSet[m.Version] {
			continue
		}
		if strings.TrimSpace(m.Down) == "" {
			return rolled, fmt.Errorf("migrate: version %d (%s) has no %04d_%s%s and cannot be rolled back",
				m.Version, m.Name, m.Version, m.Name, downSuffix)
		}
		tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
		if err != nil {
			return rolled, err
		}
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", lockKey); err != nil {
			_ = tx.Rollback(ctx)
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
	appliedSet, hashes, err := r.applied(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Status, 0, len(ms))
	for _, m := range ms {
		st := Status{Version: m.Version, Name: m.Name, Applied: appliedSet[m.Version], Reversible: m.Down != ""}
		if st.Applied {
			st.Checksum = hashes[m.Version]
			st.Drifted = st.Checksum != m.Hash
		}
		out = append(out, st)
	}
	return out, nil
}

func (r *Runner) ensureTable(ctx context.Context) error {
	_, err := r.pool.Exec(ctx, "SELECT pg_advisory_lock($1)", lockKey)
	if err != nil {
		return err
	}
	defer func() {
		_, _ = r.pool.Exec(context.WithoutCancel(ctx), "SELECT pg_advisory_unlock($1)", lockKey)
	}()
	_, err = r.pool.Exec(ctx, tableDDL)
	return err
}

func (r *Runner) applied(ctx context.Context) (map[int]bool, map[int]string, error) {
	var exists bool
	if err := r.pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM information_schema.tables WHERE table_schema = 'public' AND table_name = 'schema_migrations')`,
	).Scan(&exists); err != nil {
		return nil, nil, err
	}
	appliedSet := map[int]bool{}
	hashes := map[int]string{}
	if !exists {
		return appliedSet, hashes, nil
	}
	rows, err := r.pool.Query(ctx, `SELECT version, checksum FROM schema_migrations ORDER BY version`)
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
var ErrNotDevelopmentDatabase = errors.New("migrate: refusing to destroy a database whose name does not look like a local development or test database")

// DestroyAndReplay drops the public schema and re-applies every migration. It
// only runs when the target database name ends in _dev, _local, _test or
// _integration, and the URL points at a loopback host. This exists because the
// master brief requires migrations to be tested against a clean database, and
// the safety must live in code rather than in a warning to the operator.
func (r *Runner) DestroyAndReplay(ctx context.Context, allowDestructive bool, dbName string, host string) error {
	if !allowDestructive {
		return errors.New("migrate: clean-and-replay requires ALLOW_DESTRUCTIVE_MIGRATIONS=true")
	}
	if !looksDisposable(dbName, host) {
		return fmt.Errorf("%w: database %q on %q", ErrNotDevelopmentDatabase, dbName, host)
	}
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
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
	_, err = r.Up(ctx, 0)
	return err
}

func looksDisposable(dbName, host string) bool {
	disposableHost := host == "localhost" || host == "127.0.0.1" || host == "::1" || host == ""
	for _, s := range []string{"_test", "_dev", "_local", "_integration", "_ci"} {
		if strings.HasSuffix(dbName, s) && disposableHost {
			return true
		}
	}
	return false
}
