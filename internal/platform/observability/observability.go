// Package observability owns structured logging, request context propagation and
// the instrumentation conventions every module must follow.
//
// Ownership: how the application emits evidence about itself. It owns no
// business meaning and decides nothing.
//
// Two non-negotiable rules implemented here:
//   - every log line passes through secret redaction, because email bodies,
//     provider tokens and customer PII have a way of ending up inside an error
//     string produced by a third-party library;
//   - message contents are never metric labels or default log attributes.
//     Correlation identifiers are used instead.
package observability

import (
	"context"
	"io"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/secrets"
)

// Context keys are an unexported type so no other package can forge them.
type ctxKey int

const (
	ctxKeyRequestID ctxKey = iota
	ctxKeyCorrelationID
	ctxKeyOrgID
	ctxKeyActorID
	ctxKeyTraceID
)

// WithRequestContext stores the identifiers that must appear on every log line
// and audit record produced while handling one request or one job.
type RequestContext struct {
	RequestID     string
	CorrelationID string
	TraceID       string
	OrgID         string
	ActorID       string
}

// NewContext returns ctx carrying rc; existing identifiers are replaced.
func NewContext(ctx context.Context, rc RequestContext) context.Context {
	ctx = withValue(ctx, ctxKeyRequestID, rc.RequestID)
	ctx = withValue(ctx, ctxKeyCorrelationID, rc.CorrelationID)
	ctx = withValue(ctx, ctxKeyTraceID, rc.TraceID)
	ctx = withValue(ctx, ctxKeyOrgID, rc.OrgID)
	return withValue(ctx, ctxKeyActorID, rc.ActorID)
}

func withValue(ctx context.Context, k ctxKey, v string) context.Context {
	if v == "" {
		return ctx
	}
	return context.WithValue(ctx, k, v)
}

// WithOrg binds a tenant to the context. Repositories read this to make
// accidental unscoped queries impossible to write quietly.
func WithOrg(ctx context.Context, orgID string) context.Context {
	return withValue(ctx, ctxKeyOrgID, orgID)
}

// WithActor binds the authenticated principal (user id, or "worker:<id>").
func WithActor(ctx context.Context, actorID string) context.Context {
	return withValue(ctx, ctxKeyActorID, actorID)
}

func (r RequestContext) Attrs() []slog.Attr {
	out := make([]slog.Attr, 0, 5)
	if r.RequestID != "" {
		out = append(out, slog.String("request_id", r.RequestID))
	}
	if r.CorrelationID != "" {
		out = append(out, slog.String("correlation_id", r.CorrelationID))
	}
	if r.TraceID != "" {
		out = append(out, slog.String("trace_id", r.TraceID))
	}
	if r.OrgID != "" {
		out = append(out, slog.String("org_id", r.OrgID))
	}
	if r.ActorID != "" {
		out = append(out, slog.String("actor_id", r.ActorID))
	}
	return out
}

// OrgIDFrom returns the tenant bound to ctx, or "" when none is bound.
func OrgIDFrom(ctx context.Context) string { return strFrom(ctx, ctxKeyOrgID) }

// ActorIDFrom returns the principal bound to ctx.
func ActorIDFrom(ctx context.Context) string { return strFrom(ctx, ctxKeyActorID) }

// RequestIDFrom returns the request identifier bound to ctx.
func RequestIDFrom(ctx context.Context) string { return strFrom(ctx, ctxKeyRequestID) }

// CorrelationIDFrom returns the correlation identifier bound to ctx. It is the
// value that ties one inbound email to every workflow run, tool call and audit
// record caused by it.
func CorrelationIDFrom(ctx context.Context) string { return strFrom(ctx, ctxKeyCorrelationID) }

// TraceIDFrom returns the execution trace identifier bound to ctx.
func TraceIDFrom(ctx context.Context) string { return strFrom(ctx, ctxKeyTraceID) }

func strFrom(ctx context.Context, k ctxKey) string {
	if v, ok := ctx.Value(k).(string); ok {
		return v
	}
	return ""
}

// Logger is the application logger.
type Logger struct {
	*slog.Logger
}

// Options configures logger construction.
type Options struct {
	Level  string
	JSON   bool
	Writer io.Writer
}

// NewLogger builds the process logger. The returned logger always redacts.
//
// A module tags its own lines with Logger.ForComponent rather than through an
// option here: two places that write the same `component` key produce a line
// where one silently overwrites the other.
func NewLogger(opts Options) *Logger {
	w := opts.Writer
	if w == nil {
		w = os.Stderr
	}

	lvl := parseLevel(opts.Level)
	var h slog.Handler
	if opts.JSON {
		h = slog.NewJSONHandler(w, &slog.HandlerOptions{Level: lvl, ReplaceAttr: replaceAttr})
	} else {
		h = slog.NewTextHandler(w, &slog.HandlerOptions{Level: lvl, ReplaceAttr: replaceAttr})
	}

	return &Logger{Logger: slog.New(&redactHandler{Handler: h})}
}

// With returns a logger carrying additional fixed attributes.
func (l *Logger) With(args ...any) *Logger {
	return &Logger{Logger: l.Logger.With(args...)}
}

// ForComponent tags a logger with the module emitting it.
func (l *Logger) ForComponent(name string) *Logger {
	return &Logger{Logger: l.Logger.With(slog.String("component", name))}
}

// parseLevel maps configuration text to a slog level. Unknown values become
// info rather than silently disabling logs.
func parseLevel(s string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

// replaceAttr keeps the output scannable: empty strings are dropped so a line
// does not fill up with `"org_id":""`, durations become "1.2s" instead of a
// nanosecond count, and every timestamp renders in UTC with an explicit Z
// rather than in whatever zone the process happened to start in.
//
// Replacing the built-in time attribute is safe: both slog handlers dispatch on
// the value's Kind, so a string here is written as a string.
func replaceAttr(_ []string, a slog.Attr) slog.Attr {
	switch a.Value.Kind() {
	case slog.KindString:
		if a.Value.String() == "" {
			return slog.Attr{}
		}
	case slog.KindDuration:
		return slog.String(a.Key, a.Value.Duration().String())
	case slog.KindTime:
		return slog.String(a.Key, a.Value.Time().UTC().Format(time.RFC3339Nano))
	}
	return a
}

// redactHandler rewrites messages and attributes through secrets redaction
// before delegating. Applied at the handler boundary so no call site can opt
// out of it.
//
// Two passes are needed, not one. An attribute value on its own ("hunter2")
// matches no pattern, so the attribute *name* has to be trusted: slog.String
// ("password", v) must be redacted because of the key. Message text is scanned
// by content because it arrives as one undifferentiated string.
type redactHandler struct {
	slog.Handler
}

func (h *redactHandler) Enabled(ctx context.Context, r slog.Level) bool {
	return h.Handler.Enabled(ctx, r)
}

func (h *redactHandler) Handle(ctx context.Context, r slog.Record) error {
	nr := slog.NewRecord(r.Time, r.Level, secrets.Redact(r.Message), r.PC)

	attrs := make([]slog.Attr, 0, r.NumAttrs()+5)
	// Context-bound identifiers are appended after the caller's own attributes
	// so a call site cannot overwrite the authoritative tenant binding.
	r.Attrs(func(a slog.Attr) bool {
		attrs = append(attrs, redactAttr(a))
		return true
	})
	rc := RequestContext{
		RequestID:     RequestIDFrom(ctx),
		CorrelationID: CorrelationIDFrom(ctx),
		TraceID:       TraceIDFrom(ctx),
		OrgID:         OrgIDFrom(ctx),
		ActorID:       ActorIDFrom(ctx),
	}
	attrs = append(attrs, rc.Attrs()...)
	nr.AddAttrs(attrs...)
	return h.Handler.Handle(ctx, nr)
}

func (h *redactHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	fixed := make([]slog.Attr, 0, len(attrs))
	for _, a := range attrs {
		fixed = append(fixed, redactAttr(a))
	}
	return &redactHandler{Handler: h.Handler.WithAttrs(fixed)}
}

func (h *redactHandler) WithGroup(name string) slog.Handler {
	return &redactHandler{Handler: h.Handler.WithGroup(name)}
}

// redactAttr redacts by attribute name for strings, and recurses into groups so
// a nested provider payload cannot carry a token through unexamined.
func redactAttr(a slog.Attr) slog.Attr {
	switch a.Value.Kind() {
	case slog.KindString:
		if secrets.IsSensitiveKey(a.Key) {
			return slog.String(a.Key, "[redacted]")
		}
		a.Value = slog.StringValue(secrets.Redact(a.Value.String()))
		return a
	case slog.KindGroup:
		children := a.Value.Group()
		out := make([]slog.Attr, 0, len(children))
		for _, child := range children {
			out = append(out, redactAttr(child))
		}
		a.Value = slog.GroupValue(out...)
		return a
	default:
		return a
	}
}
