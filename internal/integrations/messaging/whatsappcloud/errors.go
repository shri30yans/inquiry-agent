package whatsappcloud

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/zyphrlabs/inquiry-agent/internal/integrations/messaging"
)

// This file turns what the provider said into what an operator can act on. The
// primary evidence is the HTTP status, which is stable and documented. The
// numeric codes below only refine it, so an unlisted code still produces a
// correct (merely less specific) answer rather than falling through to
// "unreachable" because a list was incomplete.

// OAuth code family: the token is missing, expired, or was revoked. A test token
// from the developer console expires in roughly 24 hours, which is the single
// most common cause of an account that worked yesterday.
var oauthCodes = map[int]bool{102: true, 190: true, 191: true, 458: true}

// Business phone number code: the id in settings is not this application's
// number, or does not parse.
const codeInvalidPhoneNumberID = 131026

// Quota codes Meta returns with a 429, listed so the detail text can name the
// specific limit rather than "too many requests".
var quotaCodes = map[int]bool{4: true, 33: true, 613: true, 131047: true, 131049: true, 131056: true}

// connectionProblemFor classifies a failed call for TestConnection and the
// webhook handshake.
func connectionProblemFor(r apiResult) *messaging.ConnectionError {
	if r.Cause != nil && r.Stage != stageAnswered {
		return transportProblem(r)
	}
	switch {
	case r.StatusCode == statusUnauthorized:
		return problem(messaging.ProblemCredentials,
			"the provider rejected the access token (HTTP 401). A WhatsApp test token expires about 24 hours "+
				"after it is issued; a long-lived system-user token is revoked with the user that owns it.", r.Cause)
	case r.StatusCode == statusForbidden || isOAuthCode(r.ProviderErr.Code):
		return problem(messaging.ProblemCredentials, fmt.Sprintf(
			"the provider refused this token (HTTP %d, code %d: %s). Check that the token is current and that "+
				"the system user is still enabled.", r.StatusCode, r.ProviderErr.Code, safeDetail(r)), r.Cause)
	case r.StatusCode == http.StatusMethodNotAllowed:
		return problem(messaging.ProblemUnsupported,
			"the provider answered the endpoint with 405, which means the request was built against the wrong "+
				"API version or path.", r.Cause)
	case r.StatusCode == statusNotFound || r.ProviderErr.Code == codeInvalidPhoneNumberID:
		return problem(messaging.ProblemNumberNotConfigured, fmt.Sprintf(
			"the business phone number id in this account's settings was not found (HTTP %d, code %d: %s). It is "+
				"the numeric id from the WhatsApp Business developer console, not the customer-visible phone number.",
			r.StatusCode, r.ProviderErr.Code, safeDetail(r)), r.Cause)
	case r.StatusCode == statusTooManyRequests:
		return problem(messaging.ProblemRateLimited, fmt.Sprintf(
			"the provider applied a send limit to this account (HTTP 429, code %d). Nothing is misconfigured; "+
				"retry later.", r.ProviderErr.Code), r.Cause)
	case r.StatusCode >= statusBadRequest && r.StatusCode < 500:
		return problem(messaging.ProblemUnsupported, fmt.Sprintf(
			"the provider refused the request (HTTP %d: %s).", r.StatusCode, safeDetail(r)), r.Cause)
	default:
		return problem(messaging.ProblemUnreachable, fmt.Sprintf(
			"the provider answered HTTP %d: %s", r.StatusCode, safeDetail(r)), r.Cause)
	}
}

// transportProblem classifies a failure that never produced an HTTP answer.
func transportProblem(r apiResult) *messaging.ConnectionError {
	err := r.Cause
	if errors.Is(err, context.DeadlineExceeded) {
		return problem(messaging.ProblemTimeout,
			"the provider did not answer within the configured request timeout.", err)
	}
	if isNotStartedFailure(err) {
		return problem(messaging.ProblemUnreachable,
			"the Graph API endpoint could not be reached. Check base_url, api_version and this host's egress: "+
				err.Error(), err)
	}
	return problem(messaging.ProblemTimeout,
		"the connection to the provider ended before an answer arrived: "+err.Error(), err)
}

// isRateLimit reports whether a refusal means "come back later", which is the
// difference between requeuing a job and failing it. A 5xx is not listed here
// because classifySend already routes every server-side failure to the unknown
// state, and Send returns that one first: a 5xx travels as ErrDeliveryUnknown,
// which forces reconciliation rather than a blind retry that could duplicate the
// message.
func isRateLimit(r apiResult) bool {
	if r.StatusCode == statusTooManyRequests {
		return true
	}
	_, coded := quotaCodes[r.ProviderErr.Code]
	return coded && r.StatusCode >= statusBadRequest
}

func isOAuthCode(code int) bool { return oauthCodes[code] }

// safeDetail returns a redacted, bounded description of what the provider said.
// Provider error text can echo request content, so nothing from the wire reaches
// a caller or a log line without passing through here.
func safeDetail(r apiResult) string {
	if r.ProviderErr.Message != "" {
		return redact(truncateOneLine(r.ProviderErr.Message, 300))
	}
	if r.Cause != nil {
		return redact(truncateOneLine(r.Cause.Error(), 300))
	}
	return "no detail"
}

// problem builds a classified, redacted connection error.
func problem(p messaging.ConnectionProblem, detail string, err error) *messaging.ConnectionError {
	return &messaging.ConnectionError{Problem: p, Detail: redact(detail), Err: err}
}
