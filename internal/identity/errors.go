package identity

import "errors"

// Expected conditions in this module. Callers branch on these with errors.Is;
// the wrapped message carries the context, the sentinel carries the meaning.
var (
	// ErrNotFound is a lookup that matched no row.
	ErrNotFound = errors.New("identity: not found")

	// ErrInvalidInput is a domain rule violated before any database call.
	ErrInvalidInput = errors.New("identity: invalid input")

	// ErrAuthLinkConflict means a verified external identity cannot safely claim
	// the existing profile associated with its email address.
	ErrAuthLinkConflict = errors.New("identity: external identity cannot be linked to this profile")

	// ErrNotMember is a scoped read or write that matched no membership in the
	// requested organization. It is also the answer to a request naming a
	// foreign org: the repository cannot confirm the user exists elsewhere.
	ErrNotMember = errors.New("identity: not a member of this organization")

	// ErrPermissionDenied is a membership that exists but does not grant the
	// requested action.
	ErrPermissionDenied = errors.New("identity: permission denied")

	// ErrInvalidRole is role text outside owner|admin|agent.
	ErrInvalidRole = errors.New("identity: invalid role")

	// ErrInvalidToken represents a token Supabase rejected.
	ErrInvalidToken = errors.New("identity: invalid token")

	// ErrUserDisabled is an account blocked from authenticating. The status is
	// kept rather than the row deleted, so audit stays attributable.
	ErrUserDisabled = errors.New("identity: user is disabled")

	// ErrVerifierNotConfigured means Supabase URL or anon key is missing.
	ErrVerifierNotConfigured = errors.New("identity: token verifier is not configured")

	// ErrEmailUnconfirmed prevents an unverified external identity from claiming
	// a profile by email during first-time linking.
	ErrEmailUnconfirmed = errors.New("identity: email address is not confirmed")
)
