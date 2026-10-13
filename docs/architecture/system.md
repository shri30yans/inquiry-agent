# System shape

One modular Go codebase with two processes, one PostgreSQL database and one TypeScript frontend:

```text
Browser ──/app, /api──> API ──> identity · inbox · workflows · assistant ──> PostgreSQL
                         ▲                                          ▲
Meta webhook ────────────┘                                          │
Email adapter <──IMAP/SMTP──> worker ── sync · automations · drafts · sweeps
```

There is one conversation and message model and one contact model. Email and WhatsApp adapters translate provider requests and responses into channel-neutral types. Application services own authorization, encryption, persistence, deduplication and status handling.

## Inbound

- **WhatsApp:** Meta calls `/webhooks/whatsapp`. The handler verifies the raw-body signature, the adapter decodes events, and `inbox.WhatsAppIngestor` stores the provider event, conversation, message and contact link in one transaction.
- **Email:** the worker lists active mailboxes and syncs each one. A per-account PostgreSQL advisory lock allows one sync per mailbox across processes, so the saved cursor only moves forward; a concurrent manual sync gets "already running". Failures increment `provider_sync_state.consecutive_failures` and surface in workspace health.
- **Contacts:** every stored inbound message resolves its sender by normalised identity (lower-cased email, E.164 phone). A new sender becomes a contact; an existing contact, including one entered by hand, is reused. The conversation is linked if it has no contact. A transaction-scoped advisory lock prevents duplicate contacts when a new sender's first messages arrive concurrently. Email identities are recorded as system-inferred; WhatsApp numbers as provider-verified.

Both paths deduplicate by provider message identity.

## Outbound

A staff member submits a reply with a `client_request_id` generated once per reply:

1. **Reserve:** the reply is inserted as a `queued` outbound message keyed by `(org_id, client_request_id)`. A repeated request returns the recorded outcome without calling the provider.
2. **Send:** the adapter is called outside any transaction. Adapters classify transport failures after the provider may have accepted the message as `unknown`.
3. **Finish:** the row is updated with the provider outcome; the conversation counters change in the same transaction.

If the process stops between 2 and 3, `inbox.ExpireStalledSends` marks the row `unknown` with `reconcile_required` after ten minutes. A person records whether it was delivered; nothing is resent automatically. Resolutions are audit logged.

## Automations

Published automations run in the worker before reply drafting, so a conversation an automation escalates is not drafted for in the same tick. Each run and its database actions commit together; one event's failure does not stop the sweep. `workflows.active_since` is set on publish and resume, and only messages received after it are processed. Published versions are immutable and cannot be deleted. Run traces are JSON objects.

## Reply drafts

The worker drafts for the latest inbound message of open conversations without a human takeover, using published knowledge found by PostgreSQL full-text search and the recent thread. Failed attempts are recorded in `assistant_draft_attempts` and retried after 1, 5 and 25 minutes, then left for staff.

## Team

Owners create invite links (`workspace_invitations`) with a role and optional note. This is the sole invitation path; membership is not invited by looking up an email address. The token is shown once, stored as a SHA-256 digest, expires after seven days and is consumed by the first acceptance. The join page reads it from the URL fragment, so it never reaches server logs. A new teammate creates an account and joins in one step; an existing user signs in and accepts.

## Transactional email

Product mail is separate from linked customer mail. Callers enqueue a named template with an idempotency key; template data is encrypted at rest. The worker claims due rows with `FOR UPDATE SKIP LOCKED`, an expiring lease and a fencing token, then sends through SES, SMTP or the development console adapter. Transient failures use exponential backoff; exhausted rows become dead letters. Delivery is at-least-once because a worker can stop after provider acceptance but before recording success. When configured with an SES SNS topic ARN, the API verifies SNS signatures and records permanent bounces and complaints as recipient suppressions. Current account and notification flows do not enqueue mail yet.

## Known limits

- No native Gmail or Microsoft Graph integration; IMAP IDLE is not used, so email latency equals the poll interval.
- WhatsApp templates are entered by hand and not synced from Meta; the 24-hour customer-service window is not enforced before sending; inbound media is not downloaded; there is no endpoint to start a new outbound conversation.
- Mailboxes are synced sequentially by one worker loop. There is no general job queue yet; sweeps run on the worker tick.
- Contacts cannot be merged from the UI, and identities cannot be edited after creation. Lists are capped at 200 rows without pagination.
- Transactional mail now has an encrypted, idempotent outbox with retries, SES/SMTP/console adapters, and an optional signed SES SNS bounce/complaint endpoint. Account recovery, verification, invitation email, SLA email, and daily digests are not wired yet; invitations remain shared links and SLA alerts are in-app only.
- Several length limits are counted in bytes on the server and in characters in the browser.
- Outbound coordination lives in `internal/httpapi/replies.go`; it should move into `internal/inbox` behind a service interface.
