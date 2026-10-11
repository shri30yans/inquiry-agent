// Command toolkit is the operator-facing CLI: migrations, first-run bootstrap
// and local process orchestration.
//
// It is deliberately separate from the API and worker binaries: a migration
// runner must be runnable (and revocable) independently of the process that
// serves customer traffic.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/config"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/migrate"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "toolkit: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return usage(nil)
	}
	switch args[0] {
	case "migrate":
		return runMigrate(args[1:])
	case "help", "-h", "--help":
		return usage(nil)
	default:
		return usage(fmt.Errorf("unknown command %q", args[0]))
	}
}

func usage(err error) error {
	_, _ = fmt.Fprint(os.Stderr, `usage:
  toolkit migrate up [N]        apply pending migrations (all, or up to version N)
  toolkit migrate down [N]      roll back the N most recent migrations
  toolkit migrate status        show applied, pending and drifted migrations
  toolkit migrate clean-replay  DROP the schema and re-apply (disposable databases only)

`)
	if err != nil {
		return fmt.Errorf("usage: %w", err)
	}
	return nil
}

func runMigrate(args []string) error {
	if len(args) == 0 {
		return usage(fmt.Errorf("migrate needs a subcommand"))
	}
	cfg, pool, ctx, cancel, err := connect()
	if err != nil {
		return err
	}
	defer cancel()
	defer pool.Close()

	dir := os.Getenv("MIGRATIONS_DIR")
	if dir == "" {
		dir = "migrations"
	}
	runner := migrate.NewRunner(pool, dir, func(f string, a ...any) { fmt.Printf(f+"\n", a...) })

	switch args[0] {
	case "up":
		stop := 0
		if len(args) > 1 {
			n, err := strconv.Atoi(args[1])
			if err != nil {
				return fmt.Errorf("migrate up: %q is not a version", args[1])
			}
			stop = n
		}
		applied, err := runner.Up(ctx, stop)
		if err != nil {
			return err
		}
		if len(applied) == 0 {
			fmt.Println("database is up to date")
			return nil
		}
		fmt.Printf("applied %d migration(s)\n", len(applied))
		return nil

	case "down":
		n := 1
		if len(args) > 1 {
			v, err := strconv.Atoi(args[1])
			if err != nil {
				return fmt.Errorf("migrate down: %q is not a count", args[1])
			}
			n = v
		}
		rolled, err := runner.Down(ctx, n)
		if err != nil {
			return err
		}
		fmt.Printf("rolled back %d migration(s): %s\n", len(rolled), strings.Join(rolled, ", "))
		return nil

	case "status":
		st, err := runner.Status(ctx)
		if err != nil {
			return err
		}
		fmt.Printf("%-6s %-28s %-8s %-10s %s\n", "VER", "NAME", "STATE", "REVERSIBLE", "NOTE")
		for _, s := range st {
			state := "pending"
			note := ""
			if s.Applied {
				state = "applied"
				if s.Drifted {
					note = "CHECKSUM DRIFT - file changed after apply"
				}
			}
			rev := "yes"
			if !s.Reversible {
				rev = "no"
			}
			fmt.Printf("%-6d %-28s %-8s %-10s %s\n", s.Version, s.Name, state, rev, note)
		}
		return nil

	case "clean-replay":
		if os.Getenv("ALLOW_DESTRUCTIVE_MIGRATIONS") != "true" {
			return fmt.Errorf("migrate clean-replay requires ALLOW_DESTRUCTIVE_MIGRATIONS=true and a disposable database")
		}
		dbName, host := parseURLParts(cfg.DB.URL)
		if err := runner.DestroyAndReplay(ctx, true, dbName, host); err != nil {
			return err
		}
		fmt.Printf("replayed every migration into %q\n", dbName)
		return nil

	default:
		return usage(fmt.Errorf("unknown migrate subcommand %q", args[0]))
	}
}

func connect() (config.Config, *pgxpool.Pool, context.Context, context.CancelFunc, error) {
	cfg, err := config.Load()
	if err != nil {
		return config.Config{}, nil, nil, nil, err
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	pool, err := pgxpool.New(ctx, cfg.DB.URL)
	if err != nil {
		cancel()
		return cfg, nil, nil, nil, fmt.Errorf("connect: %w", scrub(err, cfg.DB.URL))
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		cancel()
		return cfg, nil, nil, nil, fmt.Errorf("ping: %w", scrub(err, cfg.DB.URL))
	}
	return cfg, pool, ctx, cancel, nil
}

// scrub removes the password from any error that echoed the connection string.
func scrub(err error, url string) error {
	if i := strings.LastIndex(url, "@"); i > 0 {
		head := url[:i]
		if j := strings.LastIndex(head, ":"); j > 0 && j > strings.Index(head, "//") {
			return fmt.Errorf("%s", strings.ReplaceAll(err.Error(), head[j+1:], "******"))
		}
	}
	return fmt.Errorf("%s", err.Error())
}

func parseURLParts(url string) (string, string) {
	rest := url
	if i := strings.Index(rest, "//"); i >= 0 {
		rest = rest[i+2:]
	}
	if i := strings.LastIndex(rest, "@"); i >= 0 {
		rest = rest[i+1:]
	}
	host := ""
	if i := strings.Index(rest, "/"); i >= 0 {
		host = rest[:i]
		rest = rest[i+1:]
	}
	if i := strings.IndexAny(rest, "?"); i >= 0 {
		rest = rest[:i]
	}
	return rest, host
}

// _ keeps the pgx import honest about which driver we expect even if bootstrap
// moves packages later.
var _ = pgx.ErrNoRows
