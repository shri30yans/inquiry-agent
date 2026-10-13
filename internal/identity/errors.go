package identity

import "errors"

// Expected conditions in this module. Callers branch on these with errors.Is;
// the wrapped message carries the context, the sentinel carries the meaning.
//
// ErrInvalidCredentials is deliberately returned for both "no such account" and
// "wrong password". Distinguishing them turns the login endpoint into an account
// enumeration oracle, which is a real risk for a B2B tool where the email
// address is the username and the customer list is commercially sensitive.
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

	// ErrDuplicateSlug means another organization holds the URL identifier.
	ErrDuplicateSlug = errors.New("identity: organization slug already taken")

	// ErrAlreadyMember is the organization_memberships_org_user_key violation.
	ErrAlreadyMember = errors.New("identity: user is already a member")

	// ErrDuplicateToken means two sessions were minted with the same bearer
	// token. With 256 bits of CSPRNG behind each token this cannot happen from
	// randomness alone, so it is reported rather than retried silently: it would
	// mean the entropy source or the token path is broken.
	ErrDuplicateToken = errors.New("identity: session token collision")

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

	// ErrSessionExpired covers both a passed expires_at and a revoked session:
	// to a bearer of the token the required action is identical (log in again),
	// and reporting the difference would let a stolen token be aged.
	ErrSessionExpired = errors.New("identity: session expired")

	// ErrInvalidToken is a bearer token or external assertion that is not
	// well-formed, or whose signature or claims do not verify.
	ErrInvalidToken = errors.New("identity: invalid token")

	// ErrInvalidCredentials is a failed app-mode login, for either reason.
	ErrInvalidCredentials = errors.New("identity: invalid credentials")

	// ErrUserDisabled is an account blocked from authenticating. The status is
	// kept rather than the row deleted, so audit stays attributable.
	ErrUserDisabled = errors.New("identity: user is disabled")

	// ErrOrgInactive is an action attempted against a tenant that is not in a
	// state permitting it.
	ErrOrgInactive = errors.New("identity: organization is not active")

	// ErrVerifierNotConfigured means the deployment selected an authentication
	// mode whose external dependencies are absent. It is a configuration
	// condition, not a fatal error: AUTH_MODE=supabase must not stop the app
	// from booting merely because a project has not been created yet.
	ErrVerifierNotConfigured = errors.New("identity: token verifier is not configured")

	// ErrWeakPassword is a password below the minimum length enforced here.
	ErrWeakPassword = errors.New("identity: password is too weak")
)
