package db

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

const dialTimeout = 5 * time.Second

// The retry classifier decides whether a transient outage becomes a retried job
// or permanently lost work, so each SQLSTATE worth retrying is listed by name.
func TestRetryableSQLStates(t *testing.T) {
	retryable := []string{
		"40001", // serialization_failure
		"40P01", // deadlock_detected
		"08000", // exception_on_connection
		"08003", // connection_does_not_exist
		"08006", // connection_failure
		"57P01", // admin_shutdown
		"53300", // too_many_connections
		"53400", // configuration_limit_exceeded
		"53200", // out_of_memory
		"55P03", // lock_not_available
	}
	for _, code := range retryable {
		err := &pgconn.PgError{Code: code, Message: "boom"}
		if !Retryable(err) {
			t.Errorf("SQLSTATE %s should be retryable", code)
		}
	}

	final := []string{
		"23505", // unique_violation: a dedupe decision, not a glitch
		"23503", // foreign_key_violation
		"23514", // check_violation
		"22P02", // invalid_text_representation
		"42601", // syntax_error
		"42501", // insufficient_privilege
		"25006", // read_only_sql_transaction
	}
	for _, code := range final {
		err := &pgconn.PgError{Code: code, Message: "boom"}
		if Retryable(err) {
			t.Errorf("SQLSTATE %s must not be retried", code)
		}
	}
}

func TestRetryableClassificationPrefersTheSQLSTATE(t *testing.T) {
	// A constraint violation wrapped in connection noise is still a constraint
	// violation: retrying it just repeats the same failed write.
	wrapped := fmt.Errorf("insert failed: %w", &pgconn.PgError{Code: "23505"})
	if Retryable(wrapped) {
		t.Error("a wrapped unique violation was classified as retryable")
	}
}

// Connection-level failures are recognised by type, never by message text: a
// classifier that quietly stops matching after a dependency rewords an error
// turns a transient outage into permanent data loss.
func TestRetryableConnectionErrors(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"eof", io.EOF, true},
		{"unexpected eof", io.ErrUnexpectedEOF, true},
		{"reset", syscall.ECONNRESET, true},
		{"broken pipe", syscall.EPIPE, true},
		{"refused", syscall.ECONNREFUSED, true},
		{"wrapped reset", fmt.Errorf("dial: %w", syscall.ECONNRESET), true},
		{"connect error", dialFailure(), true},
		{"pool connection closed", pgconn.ErrConnClosed, true},
		{"dns failure", &net.DNSError{Err: "no such host", Name: "db.internal"}, true},
		{"read deadline", fmt.Errorf("query: %w", os.ErrDeadlineExceeded), true},
		// A caller who cancelled is not an outage: the request is gone, and the
		// context is dead so a retry cannot succeed anyway. A statement that ran
		// out of its own timeout is transient, so it does get retried.
		{"cancelled by caller", context.Canceled, false},
		{"wrapped cancel", fmt.Errorf("exec: %w", context.Canceled), false},
		{"plain deadline", context.DeadlineExceeded, true},
		{"ordinary bug", errors.New("repository: nil pointer"), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Retryable(c.err); got != c.want {
				t.Errorf("Retryable(%v) = %v, want %v", c.err, got, c.want)
			}
		})
	}
}

// dialFailure asks the driver for its real connection error instead of
// hand-building one: pgconn.ConnectError keeps its cause in an unexported field,
// so a literal cannot be constructed that the classifier would see in production.
func dialFailure() error {
	ctx, cancel := context.WithTimeout(context.Background(), dialTimeout)
	defer cancel()
	_, err := pgconn.Connect(ctx, "postgres://nobody@127.0.0.1:1/none?connect_timeout=1")
	if err == nil {
		return errors.New("db test: something accepted a connection on port 1")
	}
	return err
}

// A driver error that echoed the connection string must not carry the password
// into a log or an API response.
func TestOpenErrorsAreRedacted(t *testing.T) {
	err := errors.New(`failed to connect to postgres://alice:s3cret@db.internal:5432/app (SQLSTATE 28P01)`)
	got := redacted(err).Error()
	if strings.Contains(got, "s3cret") {
		t.Errorf("password survived redaction: %s", got)
	}
	if !strings.Contains(got, "28P01") {
		t.Errorf("redaction dropped the diagnostic part: %s", got)
	}
}

func TestSanitizeApplicationName(t *testing.T) {
	if got := sanitizeApplicationName(""); got != "inquiry-agent" {
		t.Errorf("empty name = %q", got)
	}
	if got := sanitizeApplicationName("worker"); got != "worker" {
		t.Errorf("short name changed: %q", got)
	}
	long := sanitizeApplicationName(strings.Repeat("a", 500))
	if len(long) != 60 {
		t.Errorf("name truncated to %d chars, want 60", len(long))
	}
}
