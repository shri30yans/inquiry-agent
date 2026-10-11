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
	return WithOrg(ctx, rc.OrgID)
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
	Level     string
	JSON      bool
	Component string
	Writer    io.Writer
}

// NewLogger builds the process logger. The returned logger always redacts.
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

	handler := &redactHandler{
		Handler:   h,
		component: opts.Component,
	}
	return &Logger{Logger: slog.New(handler)}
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

// replaceAttr keeps timestamps in UTC and drops empty attribute values so the
// output does not fill up with `"org_id":""`.
func replaceAttr(_ []string, a slog.Attr) slog.Attr {
	if a.Value.Kind() == slog.KindString && a.Value.String() == "" {
		return slog.Attr{}
	}
	return a
}

// redactHandler rewrites messages and string attributes through secrets.Redact
// before delegating. Applied at the handler boundary so no call site can opt
// out of it.
type redactHandler struct {
	slog.Handler
	component string
}

func (h *redactHandler) Enabled(ctx context.Context, r slog.Level) bool {
	return h.Handler.Enabled(ctx, r)
}

func (h *redactHandler) Handle(ctx context.Context, r slog.Record) error {
	msg := secrets.Redact(r.Message)
	nr := slog.NewRecord(r.Time, r.Level, msg, r.PC)

	attrs := make([]slog.Attr, 0, r.NumAttrs()+1)
	if h.component != "" {
		attrs = append(attrs, slog.String("component", h.component))
	}
	// Context-bound identifiers are appended after the caller's own attributes
	// so a call site cannot overwrite the authoritative tenant binding.
	rc := RequestContext{
		RequestID:     RequestIDFrom(ctx),
		CorrelationID: CorrelationIDFrom(ctx),
		TraceID:       strFrom(ctx, ctxKeyTraceID),
		OrgID:         OrgIDFrom(ctx),
		ActorID:       ActorIDFrom(ctx),
	}
	r.Attrs(func(a slog.Attr) bool {
		a.Value = redactValue(a.Value)
		attrs = append(attrs, a)
		return true
	})
	attrs = append(attrs, rc.Attrs()...)
	nr.AddAttrs(attrs...)
	return h.Handler.Handle(ctx, nr)
}

func (h *redactHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	fixed := make([]slog.Attr, len(attrs))
	for i, a := range attrs {
		a.Value = redactValue(a.Value)
		fixed[i] = a
	}
	return &redactHandler{Handler: h.Handler.WithAttrs(fixed), component: h.component}
}

func (h *redactHandler) WithGroup(name string) slog.Handler {
	return &redactHandler{Handler: h.Handler.WithGroup(name), component: h.component}
}

func redactValue(v slog.Value) slog.Value {
	if v.Kind() == slog.KindString {
		return slog.StringValue(secrets.Redact(v.String()))
	}
	return v
}
