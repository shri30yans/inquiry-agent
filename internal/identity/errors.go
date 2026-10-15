package identity

import "errors"

// Expected conditions in this module. Callers branch on these with errors.Is;
// the wrapped message carries the context, the sentinel carries the meaning.
var (
	// ErrNotFound is a lookup that matched no row.
	ErrNotFound = errors.New("identity: not found")

	// ErrInvalidInput is a domain rule violated before any database call.
	ErrInvalidInput = errors.New("identity: invalid input")

	// ErrDuplicateEmail is the users_email_key violation: one address is one
	// person across the whole platform.
	ErrDuplicateEmail = errors.New("identity: email already registered")

	// ErrDuplicateAuthSubject means an external IdP subject is already claimed
	// by another user row.
	ErrDuplicateAuthSubject = errors.New("identity: external identity already registered")

	// ErrAuthLinkConflict means a verified external identity cannot safely claim
	// the existing profile associated with its email address.
	ErrAuthLinkConflict = errors.New("identity: external identity cannot be linked to this profile")

	// ErrDuplicateSlug means another organization holds the URL identifier.
	ErrDuplicateSlug = errors.New("identity: organization slug already taken")

	// ErrAlreadyMember is the organization_memberships_org_user_key violation.
	ErrAlreadyMember = errors.New("identity: user is already a member")

	// ErrNotMember is a scoped read or write that matched no membership in the
	// requested organization. It is also the answer to a request naming a
	// foreign org: the repository cannot confirm the user exists elsewhere.
	ErrNotMember = errors.New("identity: not a member of this organization")

	// ErrPermissionDenied is a membership that exists but does not grant the
	// requested action.
	ErrPermissionDenied = errors.New("identity: permission denied")

	// ErrLastOwner is the invariant that an organization must keep at least one
	// owner: the demotion or removal in question would strand the tenant.
	ErrLastOwner = errors.New("identity: organization must keep an owner")

	// ErrNoOwner is raised when activating an organization that has no owner to
	// be accountable for what its automation will do.
	ErrNoOwner = errors.New("identity: organization has no owner")

	// ErrInvalidRole is role text outside owner|admin|agent.
	ErrInvalidRole = errors.New("identity: invalid role")

	// ErrInvalidToken represents a token Supabase rejected.
	ErrInvalidToken = errors.New("identity: invalid token")

	// ErrUserDisabled is an account blocked from authenticating. The status is
	// kept rather than the row deleted, so audit stays attributable.
	ErrUserDisabled = errors.New("identity: user is disabled")

	// ErrOrgInactive is an action attempted against a tenant that is not in a
	// state permitting it.
	ErrOrgInactive = errors.New("identity: organization is not active")

	// ErrVerifierNotConfigured means Supabase URL or anon key is missing.
	ErrVerifierNotConfigured = errors.New("identity: token verifier is not configured")

	// ErrEmailUnconfirmed prevents an unverified external identity from claiming
	// a profile by email during first-time linking.
	ErrEmailUnconfirmed = errors.New("identity: email address is not confirmed")
)
