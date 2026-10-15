# Account authentication rebuild

## What caused the failure

The browser previously stored a pending workspace creation command in local
storage and callback query parameters. Fetching the authenticated session replayed
that command. Auth callbacks, route queries and multiple tabs could therefore
retry a non-idempotent operation. Organization creation inspected a principal
snapshot before entering a separate creation transaction. That snapshot could
already be stale, and a human-readable workspace slug added an unrelated source
of conflicts to login.

Separately, Supabase can return an intentionally obfuscated signup response for
an existing email. Absence of a provider session does not prove that a new user
was created or that an email was sent. The original UI made both assumptions.

## Ownership and invariants

- Supabase owns credentials, email verification, access tokens and recovery.
- Inquiry owns the verified profile, authorization and selected account.
- `user_accounts.user_id` is a primary key: one saved account per person.
- Its composite foreign key requires a membership in the saved account.
  Membership revocation remains explicit state and fails authorization.
- `EnsureAccount` locks the user row before reading memberships or the mapping.
  It trusts the supplied principal's user ID only. Concurrent requests reread
  the committed mapping and converge on the same account.
- Existing eligible memberships resolve deterministically: owner first, oldest
  membership next, immutable membership ID as a final tie-breaker.
- A new person with no account history gets one account, owner membership and
  mapping in the same transaction. Its generated identifier does not depend on
  the person's name. Revoked or suspended account history cannot silently cause
  new account creation.
- Mapped inactive accounts and revoked memberships fail explicitly. They never
  fall back to another account.

Database organizations remain the internal security boundary. Account-level UX
does not remove tenant scoping from messages, channels, files, jobs or permissions.
The selected account ID is the existing organization UUID; data is not copied.

## Commands and routes

`POST /api/account/session {}` resolves the account after provider authentication.
Its input accepts no account/name selectors. `GET /api/me` is a read-only session
projection. The legacy `/api/signup` endpoint delegates to the same locked domain
operation so old clients cannot repeat the original provisioning race.

`POST /api/account/select {"account_id":"…"}` represents an explicit action,
such as opening an invitation to an account the person already belongs to. It
checks current membership under the user lock. Accepting a new invitation grants
membership and selects the account atomically with consuming the invitation.

The response includes `user` and the canonical `account`. Legacy `workspaces`
membership data remains additive compatibility metadata; the app never chooses
its scope from the first element of that list.

Normal app routes are `/app`, `/app/inbox` and `/app/settings/…`. There is no
workspace creation step or workspace switcher. Old UUID URLs redirect only when
they name the selected account. Links to another membership do not implicitly
change the current account.

## Browser boundaries

Authentication, pending invitation state and account hydration live in separate
small modules. The retired pending workspace action is discarded, never replayed.
Account hydration is shared within a tab; server transactions handle other tabs.
Provider identity changes invalidate old work and clear identity-specific caches.
Identity-bound requests validate the exact provider session used to capture the
bearer token. Provider subject IDs and Inquiry profile UUIDs are distinct types
of identity and must not be substituted for one another.

Invitations are short-lived, email/subject-bound browser intent. URL presentation
state must use a different storage key from authenticated invitation intent.
Successful acceptance clears the matching intent before further session reads,
so a subsequent network failure does not replay a consumed invitation.

Operational account failures preserve provider sign-in and offer retry. Only
authentication rejection may clear local sign-in. The account shell and auth
pages wait for account resolution before rendering their destination.

## Verification and future changes

Regression coverage exercises real PostgreSQL concurrency, stale principals,
repeat requests, same-name people, existing accounts, explicit selection,
revoked/suspended mappings, strict command input and invitations. Browser tests
cover auth-state changes and canonical/legacy routing. Keep these boundary tests
when changing the login UI or adding a new auth provider.

Completed validation: the full Go suite with PostgreSQL integration and race
detection passed; the final identity and HTTP changes also passed their race
suites. Frontend typechecking, ESLint, all 312 tests and the production build
passed. Local Chrome checks covered an authenticated login visit, an existing
account using signup, a legacy UUID URL and signed-out login. Each authenticated
case reached `/app` with one account-resolution request and no observed workspace
error flash. Chrome used intercepted provider/API responses; it did not exercise
live email delivery or the user's password. The local development database has
migration 0007 applied, and `/healthz` returns 200.

Do not attach mutations to generic session reads, infer email delivery from a
generic provider response, accept browser tenant selectors during provisioning,
or use cached membership as authority for a transaction. New account lifecycle
commands must share the same lock ordering and persisted mapping.

The local configuration currently uses the same hosted Supabase Auth project as
Trove. These application changes do not separate that identity namespace or
change its SMTP branding. A dedicated Inquiry project is a separate migration.
