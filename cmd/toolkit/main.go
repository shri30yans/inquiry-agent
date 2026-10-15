// Command toolkit is the operator-facing CLI for database migrations.
//
// It is deliberately separate from the API and worker binaries: a migration
// runner must be runnable (and revocable) independently of the process that
// serves customer traffic.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"

	"github.com/zyphrlabs/inquiry-agent/internal/jobs"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/clock"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/config"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/migrate"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := run(ctx, os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "toolkit: %v\n", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return usage(nil)
	}
	switch args[0] {
	case "migrate":
		return runMigrate(ctx, args[1:])
	case "jobs":
		return runJobs(ctx, args[1:], os.Stdout)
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
  toolkit jobs dead [limit]     list dead-lettered background work
  toolkit jobs retry <job-id>   explicitly requeue one dead-lettered job

`)
	if err != nil {
		return fmt.Errorf("usage: %w", err)
	}
	return nil
}

func runJobs(ctx context.Context, args []string, output io.Writer) error {
	if len(args) == 0 {
		return usage(errors.New("jobs needs a subcommand"))
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	database, err := db.Open(ctx, cfg.DB, "toolkit-jobs")
	if err != nil {
		return err
	}
	defer database.Close()
	queue, err := jobs.New(database.Querier(), database, clock.Real{})
	if err != nil {
		return err
	}
	switch args[0] {
	case "dead":
		limit := 100
		if len(args) > 2 {
			return errors.New("jobs dead accepts at most one limit")
		}
		if len(args) == 2 {
			limit, err = strconv.Atoi(args[1])
			if err != nil {
				return fmt.Errorf("jobs dead: %q is not a number", args[1])
			}
		}
		dead, err := queue.Dead(ctx, limit)
		if err != nil {
			return err
		}
		_, _ = fmt.Fprintln(output, "JOB ID\tTYPE\tATTEMPTS\tCREATED\tLAST ERROR\tPAYLOAD")
		for _, job := range dead {
			_, _ = fmt.Fprintf(output, "%s\t%s\t%d/%d\t%v\t%s\t%s\n", job.ID, job.Type, job.Attempts, job.MaxAttempts, job.CreatedAt, job.LastError, job.Payload)
		}
		if len(dead) == 0 {
			_, _ = fmt.Fprintln(output, "no dead-lettered jobs")
		}
		return nil
	case "retry":
		if len(args) != 2 {
			return usage(errors.New("jobs retry needs one job id"))
		}
		if err := queue.RetryDead(ctx, args[1]); err != nil {
			return err
		}
		_, _ = fmt.Fprintf(output, "requeued dead job %s\n", args[1])
		return nil
	default:
		return usage(fmt.Errorf("unknown jobs subcommand %q", args[0]))
	}
}

func runMigrate(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return usage(fmt.Errorf("migrate needs a subcommand"))
	}

	cfg, err := config.Load()
	if err != nil {
		return err
	}
	// Statement timeouts are tuned for customer queries; a migration that
	// rebuilds an index on a large table must not be killed by one.
	dbCfg := cfg.DB
	dbCfg.Statement = 0

	handle, err := db.Open(ctx, dbCfg, "toolkit-migrate")
	if err != nil {
		return err
	}
	defer handle.Close()

	dir := strings.TrimSpace(os.Getenv("MIGRATIONS_DIR"))
	if dir == "" {
		dir = "migrations"
	}
	runner := migrate.NewRunner(handle.Pool(), dir, func(f string, a ...any) {
		fmt.Fprintf(os.Stdout, f+"\n", a...)
	})

	switch args[0] {
	case "up":
		return migrateUp(ctx, runner, args[1:])
	case "down":
		return migrateDown(ctx, runner, args[1:])
	case "status":
		return migrateStatus(ctx, runner)
	case "clean-replay":
		if err := runner.DestroyAndReplay(ctx, os.Getenv("ALLOW_DESTRUCTIVE_MIGRATIONS") == "true"); err != nil {
			return err
		}
		fmt.Printf("replayed every migration into %q\n", handle.Pool().Config().ConnConfig.Database)
		return nil
	default:
		return usage(fmt.Errorf("unknown migrate subcommand %q", args[0]))
	}
}

func migrateUp(ctx context.Context, runner *migrate.Runner, args []string) error {
	stop := 0
	if len(args) > 0 {
		n, err := strconv.Atoi(args[0])
		if err != nil {
			return fmt.Errorf("migrate up: %q is not a version", args[0])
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
}

func migrateDown(ctx context.Context, runner *migrate.Runner, args []string) error {
	n := 1
	if len(args) > 0 {
		v, err := strconv.Atoi(args[0])
		if err != nil {
			return fmt.Errorf("migrate down: %q is not a count", args[0])
		}
		n = v
	}
	rolled, err := runner.Down(ctx, n)
	if err != nil {
		return err
	}
	fmt.Printf("rolled back %d migration(s): %s\n", len(rolled), strings.Join(rolled, ", "))
	return nil
}

func migrateStatus(ctx context.Context, runner *migrate.Runner) error {
	st, err := runner.Status(ctx)
	if err != nil {
		return err
	}
	fmt.Printf("%-6s %-28s %-8s %-10s %s\n", "VER", "NAME", "STATE", "REVERSIBLE", "NOTE")
	for _, s := range st {
		state, note := "pending", ""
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
}
