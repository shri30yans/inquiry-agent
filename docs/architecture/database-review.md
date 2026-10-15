# Database design and table audit

Reviewed on 2026-10-15 against the replacement baseline migrations. The clean
schema has 36 application tables and the migration runner's `schema_migrations`
table. The local rebuild applies three migrations: extensions/functions, domain
tables, then integrity constraints/indexes/triggers. It uses PostgreSQL 17.

This is a table-by-table justification, not a claim that table count proves the
design is good. A table stays only when it owns a distinct lifecycle, invariant,
query path, or history. The most questionable retained pieces and the conditions
for removing them are called out below.

## Model boundaries

- A workspace (`organizations`) is the tenant root. Membership checks happen in
  the Go API; composite tenant foreign keys also prevent cross-workspace links
  in PostgreSQL. Supabase Auth owns passwords and sessions; `users` is only the
  application profile and verified Auth subject mapping.
- A connected provider account is the integration boundary. Credentials,
  provider cursors, and deduplicated inbound provider events have separate
  retention and access rules from the account's display/configuration row.
- `customers` are people/businesses; `customer_identities` are their email,
  phone, or provider identifiers. Conversations and messages are channel-neutral
  after adapters translate provider payloads.
- A message is durable delivery evidence. A queue retry must not resend a
  customer reply whose provider outcome may be unknown. Replies reserve a
  message first; uncertain sends go through reconciliation.
- The browser uses Supabase Auth, but application data is served by the Go API.
  The baseline revokes public, `anon`, `authenticated`, and `service_role`
  access to application tables/functions where those roles exist, and removes
  default grants for future objects. This is a privilege boundary, not an RLS
  policy set.
- Assistant generation, saved replies, WhatsApp provider templates, and
  outreach are separate product concerns. AI policy does not own reusable reply
  text, and neither saved replies nor Meta templates are model prompts.

## Table audit

### Workspace, users, and access — 5

| Table | Why it exists | Decision |
| --- | --- | --- |
| `organizations` | Workspace identity and tenant boundary. | Keep. Parent for workspace-owned data. |
| `users` | App profile, role-independent display data, and mapping to Supabase's verified subject. | Keep. Auth-provider records are not a replacement for app membership/profile data. |
| `organization_memberships` | Many-to-many user/workspace membership and role. | Keep. A user can join multiple workspaces; role belongs to that relationship. |
| `workspace_invitations` | Hashed, expiring, revocable, single-use invite links. | Keep while invite links exist. This is not an email-delivery table. |
| `audit_events` | Append-only security/admin action history across different target types. | Keep. It complements typed histories because it is not the source of truth for message delivery, lead transitions, or assignments. Set an explicit retention policy before production growth. |

### Connected channels and provider state — 4

| Table | Why it exists | Decision |
| --- | --- | --- |
| `channel_accounts` | One connected mailbox, WhatsApp sender, or future intake endpoint, with provider and capability status. | Keep. Reuse for adapters; do not make one table per provider. |
| `channel_credentials` | Encrypted, rotatable provider secrets. | Keep separate from account settings so normal account reads cannot accidentally expose secrets. |
| `provider_sync_state` | Per-account cursor, last sync, and failure state. | Keep. A cursor belongs to a connection, not a workspace-wide singleton. |
| `provider_events` | Webhook/event deduplication and processing outcome. | Keep for at-least-once providers. Add bounded payload retention/cleanup; raw provider payloads must not grow forever. |

### Contacts and identity — 2

| Table | Why it exists | Decision |
| --- | --- | --- |
| `customers` | Contact profile, company, notes, tags, custom fields, and merge state. | Keep. UI may call these “Contacts”; database/product naming should converge later. |
| `customer_identities` | Multiple verified/inferred email, phone, and provider identities per contact, unique in a workspace. | Keep. Do not match people on display name. |

### Shared inbox and delivery — 6

| Table | Why it exists | Decision |
| --- | --- | --- |
| `conversations` | Channel account, contact, ownership, status, and current inbox counters for one thread. | Keep. A shared inbox depends on one conversation model. |
| `messages` | Inbound/outbound content, provider IDs, stable client request IDs, and delivery/reconciliation state. | Keep. This is the canonical record of a customer exchange. |
| `message_attachments` | Staged and sent file metadata, blob references, and expiry. | Keep while attachment upload/send is supported; file lifecycle differs from message text. |
| `conversation_assignment_events` | Assignment-change history with actor and cause. | Keep if the UI needs “who assigned this and why.” It should not be folded into a generic JSON audit record while assignment history is a product view. |
| `delivery_reconciliation_events` | Human resolution of a provider send with an unknown outcome. | Keep. It prevents an operator's delivery decision from being overwritten by retries. |
| `saved_views` | Named inbox/pipeline filters and their visibility. | Keep while users can save views. Filter JSON belongs in the view row; there is no need for a table per filter type. |

### Assistant, knowledge, attention — 8

| Table | Why it exists | Decision |
| --- | --- | --- |
| `assistant_channel_policies` | One assistant reply mode, guidance, and handoff message per workspace/channel type. | Keep. It replaces parallel Email/WhatsApp columns. Accounts of the same type currently share policy; use account-scoped overrides only if users need different behavior per mailbox/number. |
| `drafts` | Generated or human-reviewed reply proposal with source, evidence, review, and auto-send lifecycle. | Keep. A proposal is not a message until reserved/sent. |
| `assistant_draft_attempts` | Per-source-message generation failures and retry backoff. | Keep for current code. It overlaps conceptually with `background_jobs`, but has message-specific attempt semantics and the queue does not own assistant generation. Consolidate only when generation becomes explicit queue jobs and preserves the one-draft-per-source invariant. |
| `knowledge_items` | Approved, expiring facts and searchable content used as assistant grounding. | Keep. Approval/publish state is a trust boundary. |
| `knowledge_events` | Typed item edit/publish/archive history. | Keep while the product needs an audit of knowledge changes; if there is no history UI or compliance need, archive it into `audit_events` or remove it. |
| `escalation_rules` | User-managed phrase match, priority, assignment, and SLA configuration. | Keep for the current rule editor and runtime. This overlaps with workflow actions; consolidate the editors only after workflow parity for phrase matching and SLA is delivered. |
| `conversation_escalations` | A real attention case with reason, assignee, deadline, resolution, and source. | Keep. This is operational state, separate from the rule that created it. |
| `notifications` | User-facing in-app alert and read state. | Keep. Alert delivery/read state is separate from escalation state. |

### Saved replies and provider templates — 2

| Table | Why it exists | Decision |
| --- | --- | --- |
| `email_reply_templates` | Workspace-owned editable email snippets, including subject/body. | Keep. These are Saved replies, not assistant prompts or outreach campaigns. |
| `message_templates` | Local reference to WhatsApp templates approved and owned by Meta, scoped to the connected WhatsApp account and language. | Keep separate. Inquiry editing changes local labels/variable metadata only; it does not submit or edit templates at Meta. |

The product should present one **Saved replies** entry with Email and WhatsApp
sections. That is a navigation/UI unification; the underlying constraints and
provider ownership differ, so combining the rows into a nullable-field template
table would add conditionals without simplifying workflows.

### Pipeline — 2

| Table | Why it exists | Decision |
| --- | --- | --- |
| `leads` | Sales opportunity with owner, stage, value, follow-up, and links to contact/conversation. | Keep. A contact can have multiple opportunities. |
| `lead_events` | Stage and key lead changes over time. | Keep if users need conversion history and outcome analytics; otherwise make event coverage explicit before retaining it as a generic activity log. |

### Automations — 3

| Table | Why it exists | Decision |
| --- | --- | --- |
| `workflows` | Automation identity, lifecycle, and current published version. | Keep. |
| `workflow_versions` | Editable drafts plus immutable published definitions. | Keep. A run needs to refer to the exact automation definition that executed. |
| `workflow_runs` | Test/live input snapshot, trace, and outcome, including duplicate-run protection. | Keep. Trace is JSON in the run; separate step tables are not justified today. |

### Durable operations — 4

| Table | Why it exists | Decision |
| --- | --- | --- |
| `background_jobs` | Idempotent scheduled work with leases, bounded retries, completion pruning, and dead-letter state. | Keep one queue table. It handles sync/sweeps; it must not be used to blindly retry an uncertain customer send. |
| `transactional_email_outbox` | Encrypted, retryable product-email intent. | **Weakest case in this schema.** Sender and worker exist, but invitations, SLA alerts, and digests do not enqueue mail. Either finish a real producer path (starting with workspace invitations) or remove this table and its worker/config until then. |
| `transactional_email_events` | Deduplication of signed SES bounce/complaint event IDs. | Keep only with the transactional-email feature; otherwise remove with the outbox. |
| `transactional_email_suppressions` | Prevent future product mail to hard-bounced/complaining recipients. | Keep only with the transactional-email feature; otherwise remove with the outbox. |

`schema_migrations` is runner metadata rather than product data. It stores
version, filename label, checksum, apply time, and duration. The old migration
history was intentionally replaced by this baseline; future schema changes
should again be forward-only and append-only.

## Cross-table design issues

1. **Policies are per channel type, not per connected account.** Email and
   WhatsApp each get independent assistant policy rows. All connected email
   accounts in a workspace share Email policy, and all WhatsApp numbers share
   WhatsApp policy. This matches the current UI. If users ask for mailbox-level
   variation, add account-scoped overrides and controls in the channel settings
   flow instead of silently duplicating assistant settings.
2. **Two retry mechanisms exist for different work.** `background_jobs` leases
   general worker jobs. `assistant_draft_attempts` limits repeated model
   generation for one source message. The latter is a consolidation candidate,
   but not a redundant table until model generation itself is queued and
   idempotent.
3. **Escalation has two rule engines.** Simple `escalation_rules` and workflow
   actions can both route attention. One data model is premature while the
   workflow editor/runtime lacks equivalent phrase and SLA behavior. The user
   should eventually see one automation/attention entry point with simple
   presets over the same execution model.
4. **Product email is partially wired.** The operational delivery guarantees
   are implemented, but there are no enqueueing product flows. Do not call it an
   end-to-end feature until a user action creates an outbox row and the UI
   reports delivery/failure.
5. **Typed history tables and `audit_events` are not interchangeable.** Typed
   tables carry foreign keys and domain query semantics. Keep only histories
   that are displayed, used for analytics, or needed for accountability; add
   retention for high-volume event/message/provider rows.

## Product and code simplification

- **Saved replies:** one product entry with Email and WhatsApp sections. Explain
  the Meta approval boundary inline. Keep saved text out of assistant policy and
  knowledge-grounding logic.
- **Outreach:** this is a separate product/runtime from assistant replies. A
  future campaign system should own recipient eligibility/consent, sequence
  scheduling, unsubscribe/suppression, and campaign results. It can share
  `channel_accounts` and channel adapter capabilities for sending, but it should
  not reuse assistant draft settings or pretend that templates constitute a
  campaign system.
- **Adapters:** keep provider protocol code behind integration contracts. Share
  stable capabilities (connect, verify, receive, send, template lookup, media)
  where channels support them; model unsupported capabilities explicitly.
  Website intake is not implemented today. Add it by mapping secure web
  submissions into the existing customer/conversation/message path, not by
  creating a second inbox.
- **Skills:** this application does not currently expose a first-class user
  skill registry, installable skills, or an assistant tool-permission model.
  Knowledge items are approved facts; workflows are deterministic automation;
  assistant instructions are policy text. None of those is a skill. If built,
  define skills as versioned capability bundles with explicit tool permissions,
  channel scope, input/output contracts, review/publish controls, and audit
  events. Do not let arbitrary prompt text grant tools.
- **Go code:** keep the modular monolith and one durable job queue. Continue
  moving large SQL-backed use cases out of HTTP handlers when a real change
  touches them. Avoid a generic CRUD abstraction over every table.
- **Schema lifecycle:** the baseline's three files are ordered by concern:
  extensions/functions; domain tables; then keys/indexes/triggers. This gives a
  new developer a readable current schema without replaying obsolete history.

## Verification snapshot

The baseline was applied from an empty disposable PostgreSQL database and then
replayed with the project migration runner. The resulting `public` schema has
36 application tables plus `schema_migrations`, 93 foreign keys, 144 indexes,
and 27 non-internal triggers. No product rows were copied into the rebuilt
local database.
