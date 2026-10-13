package observability_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/observability"
)

func capture(t *testing.T, level string) (*observability.Logger, *bytes.Buffer) {
	t.Helper()
	buf := &bytes.Buffer{}
	lg := observability.NewLogger(observability.Options{
		Level:  level,
		JSON:   true,
		Writer: buf,
	})
	return lg, buf
}

func lastLine(t *testing.T, buf *bytes.Buffer) map[string]any {
	t.Helper()
	line := strings.TrimSpace(buf.String())
	if line == "" {
		t.Fatal("nothing was logged")
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(line), &out); err != nil {
		t.Fatalf("log line is not JSON: %v\n%s", err, line)
	}
	return out
}

// Every identifier bound to the context must appear on the line. This is the
// only way a support engineer ties one inbound email to the workflow run, tool
// call and audit record it caused, so a dropped field is a data-loss bug even
// when the log looks full.
func TestContextIdentifiersAreAttached(t *testing.T) {
	lg, buf := capture(t, "info")
	ctx := observability.NewContext(context.Background(), observability.RequestContext{
		RequestID:     "req-1",
		CorrelationID: "cor-1",
		TraceID:       "trace-1",
		OrgID:         "org-1",
		ActorID:       "user-1",
	})
	lg.InfoContext(ctx, "handled")

	got := lastLine(t, buf)
	for k, want := range map[string]string{
		"request_id":     "req-1",
		"correlation_id": "cor-1",
		"trace_id":       "trace-1",
		"org_id":         "org-1",
		"actor_id":       "user-1",
		"msg":            "handled",
	} {
		if got[k] != want {
			t.Errorf("%s = %v, want %q (line: %s)", k, got[k], want, buf.String())
		}
	}
}

func TestReadersRoundTrip(t *testing.T) {
	ctx := observability.NewContext(context.Background(), observability.RequestContext{
		RequestID: "r", CorrelationID: "c", TraceID: "t", OrgID: "o", ActorID: "a",
	})
	if got := observability.OrgIDFrom(ctx); got != "o" {
		t.Errorf("OrgIDFrom = %q", got)
	}
	if got := observability.ActorIDFrom(ctx); got != "a" {
		t.Errorf("ActorIDFrom = %q", got)
	}
	if got := observability.RequestIDFrom(ctx); got != "r" {
		t.Errorf("RequestIDFrom = %q", got)
	}
	if got := observability.CorrelationIDFrom(ctx); got != "c" {
		t.Errorf("CorrelationIDFrom = %q", got)
	}
	if got := observability.TraceIDFrom(ctx); got != "t" {
		t.Errorf("TraceIDFrom = %q", got)
	}
}

func TestEmptyValuesAreNotLogged(t *testing.T) {
	lg, buf := capture(t, "info")
	ctx := observability.WithOrg(context.Background(), "org-only")
	lg.InfoContext(ctx, "x")
	got := lastLine(t, buf)
	if got["org_id"] != "org-only" {
		t.Errorf("org_id = %v", got["org_id"])
	}
	for _, absent := range []string{"request_id", "correlation_id", "trace_id", "actor_id"} {
		if _, ok := got[absent]; ok {
			t.Errorf("%s appeared with an empty value", absent)
		}
	}
}

// A call site must not be able to relabel the tenant, because a mis-scoped log
// line is how a cross-tenant read gets mistaken for a legitimate one.
func TestContextBindingWinsOverCallSiteAttrs(t *testing.T) {
	lg, buf := capture(t, "info")
	ctx := observability.WithOrg(context.Background(), "real-org")
	lg.With(slog.String("org_id", "attacker-org")).InfoContext(ctx, "x")

	if got := lastLine(t, buf)["org_id"]; got != "real-org" {
		t.Errorf("org_id = %v; a call site overwrote the authoritative binding (line: %s)", got, buf.String())
	}
}

func TestSecretsAreRedactedEverywhere(t *testing.T) {
	cases := []struct {
		name  string
		emit  func(lg *observability.Logger, ctx context.Context)
		leak  string
		hints []string
	}{
		{
			name: "message text keeps the key",
			emit: func(lg *observability.Logger, ctx context.Context) {
				lg.ErrorContext(ctx, "imap LOGIN user=alice secret=hunter2 failed")
			},
			leak:  "hunter2",
			hints: []string{"secret="},
		},
		{
			name: "attribute redacted by name",
			emit: func(lg *observability.Logger, ctx context.Context) {
				lg.InfoContext(ctx, "connect", slog.String("password", "hunter2"))
			},
			leak:  "hunter2",
			hints: []string{"password"},
		},
		{
			name: "embedded secret in an innocent attribute",
			emit: func(lg *observability.Logger, ctx context.Context) {
				lg.InfoContext(ctx, "sync", slog.String("detail", "postgres://alice:s3cret@localhost:5432/app"))
			},
			leak:  "s3cret",
			hints: []string{"://alice:"},
		},
		{
			name: "attribute fixed with With",
			emit: func(lg *observability.Logger, ctx context.Context) {
				lg.With(slog.String("authorization", "Bearer abcdefghijklmnop")).InfoContext(ctx, "call")
			},
			leak:  "abcdefghijklmnop",
			hints: []string{"authorization"},
		},
		{
			name: "nested group value",
			emit: func(lg *observability.Logger, ctx context.Context) {
				lg.InfoContext(ctx, "provider", slog.Group("resp", slog.String("api_key", "zzzz111122223333")))
			},
			leak:  "zzzz111122223333",
			hints: []string{"api_key"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			lg, buf := capture(t, "info")
			c.emit(lg, context.Background())
			line := buf.String()
			if strings.Contains(line, c.leak) {
				t.Errorf("leaked %q in %s", c.leak, line)
			}
			if !strings.Contains(line, "[redacted]") {
				t.Errorf("nothing was redacted: %s", line)
			}
			for _, h := range c.hints {
				if !strings.Contains(line, h) {
					t.Errorf("context hint %q missing from %s", h, line)
				}
			}
		})
	}
}

// A count of tokens used is operational data, not a token. Over-redacting
// numbers would blind the very dashboards that detect a runaway agent loop.
func TestNumericAttributesSurvive(t *testing.T) {
	lg, buf := capture(t, "info")
	lg.Info("usage", slog.Int("tokens_used", 4021), slog.Duration("elapsed", 3*time.Second))
	got := lastLine(t, buf)
	if v, ok := got["tokens_used"].(float64); !ok || int(v) != 4021 {
		t.Errorf("tokens_used = %v (line: %s)", got["tokens_used"], buf.String())
	}
	if got["elapsed"] != "3s" {
		t.Errorf("elapsed = %v", got["elapsed"])
	}
}

// An unparseable level must not silence the process: a typo in LOG_LEVEL
// turning off all logging during an incident is the worst possible outcome.
func TestUnknownLevelFallsBackToInfo(t *testing.T) {
	lg, buf := capture(t, "verbose")
	lg.Debug("hidden")
	if buf.Len() > 0 {
		t.Errorf("debug was emitted: %s", buf.String())
	}
	lg.Info("visible")
	if !strings.Contains(buf.String(), "visible") {
		t.Error("info was suppressed by an unknown level")
	}
}

func TestLevelsFilter(t *testing.T) {
	for _, c := range []struct {
		level                  string
		debug, info, warn, err bool
	}{
		{level: "debug", debug: true, info: true, warn: true, err: true},
		{level: "info", debug: false, info: true, warn: true, err: true},
		{level: "warn", debug: false, info: false, warn: true, err: true},
		{level: "error", debug: false, info: false, warn: false, err: true},
	} {
		t.Run(c.level, func(t *testing.T) {
			lg, buf := capture(t, c.level)
			lg.Debug("d")
			lg.Info("i")
			lg.Warn("w")
			lg.Error("e")
			out := buf.String()
			for name, want := range map[string]bool{"d": c.debug, "i": c.info, "w": c.warn, "e": c.err} {
				got := strings.Contains(out, `"`+name+`"`)
				if got != want {
					t.Errorf("%s emitted=%v want=%v in %s", name, got, want, out)
				}
			}
		})
	}
}

func TestForComponent(t *testing.T) {
	lg, buf := capture(t, "info")
	lg.ForComponent("inbox").Info("x")
	if got := lastLine(t, buf)["component"]; got != "inbox" {
		t.Errorf("component = %v", got)
	}
}

// A deployment that spans timezones must emit one sortable time line, so
// timestamps are rendered in UTC with an explicit Z in both formats.
func TestTimestampsRenderInUTC(t *testing.T) {
	t.Run("json", func(t *testing.T) {
		lg, buf := capture(t, "info")
		lg.Info("x")
		raw, _ := lastLine(t, buf)["time"].(string)
		ts, err := time.Parse(time.RFC3339Nano, raw)
		if err != nil {
			t.Fatalf("time %q is not RFC3339: %v", raw, err)
		}
		if !strings.HasSuffix(raw, "Z") || ts.Location() != time.UTC {
			t.Errorf("time = %q, want UTC", raw)
		}
	})

	t.Run("text", func(t *testing.T) {
		buf := &bytes.Buffer{}
		lg := observability.NewLogger(observability.Options{Level: "info", Writer: buf})
		lg.Info("x")
		fields := strings.Fields(strings.TrimSpace(buf.String()))
		var raw string
		for _, f := range fields {
			if v, ok := strings.CutPrefix(f, "time="); ok {
				raw = v
			}
		}
		if raw == "" {
			t.Fatalf("no time field in %s", buf.String())
		}
		ts, err := time.Parse(time.RFC3339Nano, raw)
		if err != nil {
			t.Fatalf("time %q is not RFC3339: %v", raw, err)
		}
		if ts.Location() != time.UTC {
			t.Errorf("time = %q, want UTC", raw)
		}
	})
}
