package whatsappcloud

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/integrations/messaging"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/secrets"
)

// This file is the entire provider surface the send, connection-test and media
// logic depends on: one authorized JSON call, one bounded response, and the
// classification of how far the exchange got. It imports no WhatsApp-specific
// library, so a Graph API change costs request building and error codes here
// rather than a rewrite of the delivery-state mapping.

// callStage says how far one request actually got, which is the difference
// between "retry safely" and "reconcile first".
type callStage int

const (
	// stageNotStarted means no byte reached the wire: the request was never
	// built, or no connection was established. A retry cannot duplicate a
	// message.
	stageNotStarted callStage = iota
	// stageBodyWritten means the request was handed to the transport. Whether Meta
	// queued it is unknowable from this side, which is precisely the case
	// messaging.SendStateUnknown exists for.
	stageBodyWritten
	// stageAnswered means an HTTP status arrived, so the provider's answer is
	// evidence rather than inference.
	stageAnswered
)

// apiResult is one completed Graph API call.
type apiResult struct {
	Stage      callStage
	StatusCode int
	// Body is the response, already bounded by Limits.MaxResponseBytes.
	Body []byte
	// ProviderErr is Meta's error envelope when the status was a refusal.
	ProviderErr providerError
	// Cause is the transport failure when no status arrived.
	Cause error
}

// providerError is Meta's error envelope:
// {"error":{"message":"...","type":"OAuthException","code":190,"fbtrace_id":"..."}}
type providerError struct {
	Message string `json:"message"`
	Type    string `json:"type"`
	Code    int    `json:"code"`
	TraceID string `json:"fbtrace_id"`
}

// Error implements error. The text is provider-supplied, so anything putting it
// into an error or a log line passes it through redact first.
func (e providerError) Error() string {
	if e.Code == 0 {
		return e.Message
	}
	return fmt.Sprintf("[%d %s] %s", e.Code, e.Type, e.Message)
}

// errorEnvelope wraps providerError as it appears on the wire.
type errorEnvelope struct {
	Error providerError `json:"error"`
}

// HTTP status codes the classification depends on.
const (
	statusBadRequest      = 400
	statusUnauthorized    = 401
	statusForbidden       = 403
	statusNotFound        = 404
	statusTooManyRequests = 429
	// statusInternalError is the floor for "the provider failed after it may have
	// taken the message", which is why classification compares against it rather
	// than naming every 5xx.
	statusInternalError = 500
)

// transport is the seam that performs the wire call. Production supplies an
// *http.Client; tests substitute a RoundTripper that returns recorded answers,
// which is what lets request building, response parsing and the delivery-state
// mapping be proven without a network.
type transport interface {
	RoundTrip(req *http.Request) (*http.Response, error)
}

// httpTransport adapts *http.Client to the seam.
type httpTransport struct{ client *http.Client }

func (t httpTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return t.client.Do(req)
}

// newHTTPClient builds a client whose ceilings come from Limits rather than the
// process default: an unbounded provider call is a stuck worker.
func newHTTPClient(limits messaging.Limits) *http.Client {
	dialer := &net.Dialer{Timeout: limits.DialTimeout, KeepAlive: 30 * time.Second}
	return &http.Client{
		Timeout: limits.RequestTimeout,
		Transport: &http.Transport{
			DialContext:         dialer.DialContext,
			TLSHandshakeTimeout: limits.DialTimeout,
			MaxIdleConns:        16,
			IdleConnTimeout:     90 * time.Second,
		},
	}
}

// do performs one authorized request and reads a bounded answer. It reports every
// provider outcome through the result rather than an error, because the caller's
// decision depends on how far the exchange got, not only on whether it failed.
//
// The token is assumed present: every entry point checks it with requireCredential
// first, so a call here never goes out with an empty Authorization header.
func (a *Adapter) do(ctx context.Context, method, endpoint, token string, payload []byte) apiResult {
	var body io.Reader
	if payload != nil {
		body = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return apiResult{Stage: stageNotStarted, Cause: fmt.Errorf("whatsappcloud: build request: %w", err)}
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := a.rt.RoundTrip(req)
	if err != nil {
		return classifyTransportError(err)
	}
	defer func() { _ = resp.Body.Close() }()

	result := apiResult{Stage: stageAnswered, StatusCode: resp.StatusCode}
	data, readErr := io.ReadAll(io.LimitReader(resp.Body, a.deps.Limits.MaxResponseBytes+1))
	if readErr != nil {
		// The status arrived but the body did not. The stage stays answered
		// because a status is real evidence; the caller decides whether a
		// truncated body is fatal, and a POST must treat it as unknown.
		result.Body = data
		result.Cause = fmt.Errorf("whatsappcloud: read response after status %d: %w", resp.StatusCode, readErr)
		return result
	}
	if int64(len(data)) > a.deps.Limits.MaxResponseBytes {
		return apiResult{
			Stage:      stageAnswered,
			StatusCode: resp.StatusCode,
			Cause: fmt.Errorf("whatsappcloud: response is over the %d byte ceiling",
				a.deps.Limits.MaxResponseBytes),
		}
	}
	result.Body = data
	if resp.StatusCode >= statusBadRequest {
		result.ProviderErr = parseProviderError(data, resp.StatusCode)
	}
	return result
}

// parseProviderError extracts Meta's error envelope, falling back to a clipped
// excerpt of the body so an unparseable refusal still says something an operator
// can act on.
func parseProviderError(data []byte, statusCode int) providerError {
	var env errorEnvelope
	if err := json.Unmarshal(data, &env); err == nil && env.Error.Message != "" {
		return env.Error
	}
	excerpt := truncateOneLine(strings.TrimSpace(string(data)), 300)
	if excerpt == "" {
		excerpt = "no response body"
	}
	return providerError{
		Message: fmt.Sprintf("HTTP %d: %s", statusCode, excerpt),
	}
}

// classifyTransportError decides whether a failed round trip may have reached the
// provider. The default is the conservative answer: anything that is not
// demonstrably a connection that never opened is treated as a send whose
// disposition is unknown, because a retry of a message Meta already queued
// reaches the customer twice.
func classifyTransportError(err error) apiResult {
	if isNotStartedFailure(err) {
		return apiResult{Stage: stageNotStarted, Cause: err}
	}
	return apiResult{Stage: stageBodyWritten, Cause: err}
}

// isNotStartedFailure recognizes the failures that provably happened before any
// request byte was written: name resolution, a socket that never opened, and a
// TLS handshake that never completed.
//
// A cancelled or expired context is deliberately not one of them. A deadline can
// expire after the body left this process and before the answer arrived, and
// guessing "it never happened" there is exactly the duplicate-message failure this
// classification exists to prevent.
func isNotStartedFailure(err error) bool {
	if err == nil {
		return false
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return true
	}
	var opErr *net.OpError
	if errors.As(err, &opErr) && opErr.Op == "dial" {
		return true
	}
	var recordErr *tls.RecordHeaderError
	if errors.As(err, &recordErr) {
		return true
	}
	var hostErr *x509.HostnameError
	if errors.As(err, &hostErr) {
		return true
	}
	var authorityErr *x509.UnknownAuthorityError
	if errors.As(err, &authorityErr) {
		return true
	}
	var invalidErr *x509.CertificateInvalidError
	if errors.As(err, &invalidErr) {
		return true
	}
	return false
}

// redact is the single funnel every provider-supplied string passes through
// before it reaches an error or a log line.
func redact(s string) string { return secrets.Redact(s) }

// truncateOneLine clips s to n bytes and removes line breaks, so a provider's
// multi-line error cannot smuggle a message body into a status column.
func truncateOneLine(s string, n int) string {
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	if len(s) <= n {
		return s
	}
	return s[:n] + "...[truncated]"
}
