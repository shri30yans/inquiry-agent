# System shape

One modular Go codebase with two processes, one PostgreSQL database and one TypeScript frontend:

```text
Browser ──/app, /api──> API ──> identity · inbox · workflows · assistant ──> PostgreSQL
                         ▲                                          ▲
Meta webhook ────────────┘                                          │
Email adapter <──IMAP/SMTP──> worker ── sync · automations · drafts · sweeps
```

There is one conversation and message model and one contact model. Email and WhatsApp adapters translate provider requests and responses into channel-neutral types. Application services own authorization, encryption, persistence, deduplication and status handling.

## Persistence boundaries

Feature packages own query shapes; the consumer declares the narrow interface
it needs, and PostgreSQL implementations satisfy it at compile time. The API
composes those concrete implementations at startup, then maps domain results to
HTTP. Multi-row invariants such as contact-plus-identity creation and
lead-plus-event updates stay inside one repository operation and transaction.
The code uses feature-specific methods, not a generic CRUD repository for every
table. Identity, contacts, leads, analytics, saved views, inbox notifications,
channels, knowledge and workflow management follow this shape. Conversation
reads and several escalation, attachment and template handlers still issue SQL
at the HTTP edge; extract them when their transaction boundaries can move with
them.

## Inbound

- **WhatsApp:** Meta calls `/webhooks/whatsapp`. The handler verifies the raw-body signature, the adapter decodes events, and `inbox.WhatsAppIngestor` stores the provider event, conversation, message and contact link in one transaction.
- **Email:** the worker lists active mailboxes and syncs each one. A per-account PostgreSQL advisory lock allows one sync per mailbox across processes, so the saved cursor only moves forward; a concurrent manual sync gets "already running". Failures increment `provider_sync_state.consecutive_failures` and surface in workspace health.
- **Contacts:** every stored inbound message resolves its sender by normalised identity (lower-cased email, E.164 phone). A new sender becomes a contact; an existing contact, including one entered by hand, is reused. The conversation is linked if it has no contact. A transaction-scoped advisory lock prevents duplicate contacts when a new sender's first messages arrive concurrently. Email identities are recorded as system-inferred; WhatsApp numbers as provider-verified.

Both paths deduplicate by provider message identity.

## Outbound

Staff and the automatic-reply worker use the same outbound message identity and delivery states. Automatic replies get a request UUID when the draft is saved; staff replies get one from the browser. The message row is reserved before either path calls a provider:

1. **Reserve:** the reply is inserted as a `queued` outbound message keyed by `(org_id, client_request_id)`. A repeated request returns the recorded outcome without calling the provider.
2. **Send:** the adapter is called outside any transaction. Adapters classify transport failures after the provider may have accepted the message as `unknown`.
3. **Finish:** the row is updated with the provider outcome; the conversation counters change in the same transaction.

If the process stops between 2 and 3, `inbox.ExpireStalledSends` marks the row `unknown` with `reconcile_required` after ten minutes. The automatic draft is also closed as unknown. A person records whether it was delivered; nothing is resent automatically. Resolutions are audit logged.

## Automations

Published automations run in the worker before reply drafting, so a conversation an automation escalates is not drafted for in the same tick. Each run and its database actions commit together; one event's failure does not stop the sweep. `workflows.active_since` is set on publish and resume, and only messages received after it are processed. Published versions are immutable and cannot be deleted. Run traces are JSON objects.

## Reply drafts

Email and WhatsApp have independent policy rows in `assistant_channel_policies`: `off`, `draft_only`, or opt-in `safe_auto`, with channel-specific guidance and handoff text. The current policy scope is workspace plus channel type, so all connected mailboxes share Email policy and all WhatsApp numbers share WhatsApp policy. The worker processes the latest inbound message of open conversations without a human takeover, using published knowledge found by PostgreSQL full-text search and recent thread history. In safe-auto mode, the model must return a constrained reply intent. A deterministic gate queues only short answers that exactly match one cited, retrieved knowledge item, one short question that names a single missing customer detail, or the configured handoff. Confidence never authorizes a send. Sensitive, unsupported, or action-taking cases stay reviewable.

The automatic sender rechecks the latest message across both directions, conversation status, takeover, current channel mode, channel account state, and WhatsApp's 24-hour service window under a conversation lock immediately before reservation. Reservation and draft claim commit together. Handoffs create a `needs_attention` conversation and an escalation; the configured text is sent only when the channel permits it. Provider calls run outside the transaction; definite failures leave a reviewable draft, while ambiguous outcomes become unknown and require reconciliation. Failed generation attempts back off after 1, 5 and 25 minutes.

Workspace admins can edit per-channel assistant instructions and handoff wording. Saved replies are separate from assistant generation: the product presents one Saved replies entry with Email and WhatsApp sections, while email snippets and Meta template references keep their distinct storage constraints. A WhatsApp template must already be approved by Meta. Editing its local label or variable metadata in Inquiry does not edit or submit it to Meta; approved text and approval state remain provider-owned.

## Team

Owners create invite links (`workspace_invitations`) with a role and optional note. This is the sole invitation path; membership is not invited by looking up an email address. The token is shown once, stored as a SHA-256 digest, expires after seven days and is consumed by the first acceptance. The join page reads it from the URL fragment, so it never reaches server logs. A new teammate creates an account and joins in one step; an existing user signs in and accepts.

## Authentication

Supabase Auth owns credentials, email confirmation, password recovery, access tokens and refresh. The browser uses Supabase's client and sends its access token as a bearer token to the API. The API verifies ES256/RS256 JWT signatures locally using Supabase's cached JWKS, checks issuer, audience, expiration, role and subject, then resolves current workspace membership from PostgreSQL. It does not call Auth for each request. On the first request for an unmapped subject only, the API calls Auth once to confirm the email before linking a legacy profile or creating an application profile. Production must use asymmetric Supabase signing keys. `SUPABASE_JWT_SECRET` enables legacy HS256 verification only in development. The application stores no password hashes or auth sessions. Existing profiles without a Supabase subject can be reclaimed after the user creates and confirms a Supabase account with the same email; this preserves workspace memberships without preserving old credentials. Signup, invitation and reset forms impose no extra password-length minimum; Supabase enforces its configured project policy.

## Transactional email

Product mail is separate from linked customer mail. Callers enqueue a named template with an idempotency key; template data is encrypted at rest. The worker claims due rows with `FOR UPDATE SKIP LOCKED`, an expiring lease and a fencing token, then sends through SES, SMTP or the development console adapter. Transient failures use exponential backoff; exhausted rows become dead letters. Delivery is at-least-once because a worker can stop after provider acceptance but before recording success. When configured with an SES SNS topic ARN, the API verifies SNS signatures and records permanent bounces and complaints as recipient suppressions. Current account and notification flows do not enqueue mail yet.

## Durable jobs

`internal/jobs` provides a product-neutral PostgreSQL queue in the single `background_jobs` table. Its `queued`, `retry`, `running`, `completed` and `dead` statuses capture the full lifecycle; attempts, `available_at` and `last_error` hold retry details. A producer supplies a JSON object, an idempotency key, an optional future availability time and a bounded attempt count. Workers atomically claim due rows with `FOR UPDATE SKIP LOCKED`; each claim increments attempts and receives a lease plus a fresh fencing token. An expired lease can be reclaimed by another worker, while stale workers cannot complete, extend or fail the new owner's lease. Failures are redacted, retried with exponential backoff and dead-lettered after the attempt limit. Completed jobs are pruned after 14 days. `toolkit jobs dead` lists dead work and `toolkit jobs retry <id>` requeues one inspected row in place.

The worker schedules mailbox sync, inbox processing, escalation notifications, stalled-send cleanup and attachment cleanup through this queue. Inbox automations and draft generation run together in one job to preserve their ordering. There is no separate DLQ table. Customer reply sends remain governed by their message delivery state because a generic retry could duplicate a message already accepted by a provider.

## Known limits

- No native Gmail or Microsoft Graph integration; IMAP IDLE is not used, so email latency equals the poll interval.
- WhatsApp templates are entered and maintained by hand; metadata can be edited in Inquiry but is not synced to Meta. The 24-hour customer-service window is enforced for free-text replies; inbound media is not downloaded; there is no endpoint to start a new outbound conversation.
- Mailbox jobs currently use bounded worker concurrency; provider-level per-account locking still prevents duplicate mailbox syncs.
- Contacts cannot be merged from the UI, and identities cannot be edited after creation. Contacts, leads and workflows use bounded offset pagination.
- Transactional mail now has an encrypted, idempotent outbox with retries, SES/SMTP/console adapters, and an optional signed SES SNS bounce/complaint endpoint. Invitation email, SLA email and daily digests are not wired yet; invitations remain shared links and SLA alerts are in-app only. Supabase handles account confirmation and password recovery separately.
- Several length limits are counted in bytes on the server and in characters in the browser.
- Reply persistence, idempotency and send finalization live in `internal/inbox`; HTTP handles request validation and provider dispatch.

## Website API channel

The API process mounts `/public/v1/websites/{channelID}` outside staff authentication. The website service creates origin-bound, expiring anonymous bearer sessions and accepts idempotent text messages. Only token hashes are persisted. No claimed email/phone identity links are accepted, and visitor reads select only their own conversation's inbound and published outbound messages. PostgreSQL enforces same-tenant parent links; the session tables use RLS with no public policies or grants.

Website operator and automatic replies use the shared send coordinator. Because publication has no remote provider call, reservation and finalization commit in one transaction. `submitted` means available through polling, with no read receipt inferred. See the [API contract and limits](../website-api.md).

Assistant context selection replaces the former eight-message cutoff with a shared configurable input budget. It keeps the complete current inquiry, selects relevant earlier turns from bounded recent/full-text candidate pools, and records every omission. Incomplete history forces human review. This is bounded context retrieval, not durable qualification or commitment memory; full-text search/count work still grows with conversation history.
