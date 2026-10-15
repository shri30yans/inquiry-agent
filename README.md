# Inquiry

Inquiry is a shared workspace for small teams whose customers reach them by email, WhatsApp and a website messaging API. Every message lands in one inbox, urgent ones get an owner and an SLA, and the AI can suggest a reply or send a tightly bounded answer from facts the business has approved. Conversations, contacts, leads, knowledge and automations share one data model, and every send or handoff is recorded.

## Run locally

Prerequisites: Go 1.26+, Node 24+, PostgreSQL 17. See [Getting started](docs/getting-started.md) for database and provider setup.

```sh
make setup          # create databases and .env
make migrate-up     # apply the schema
make web-deps       # install frontend dependencies
make run-api        # API on APP_HTTP_ADDR (default :8080)
make run-worker     # mail sync, automations, assistant replies, SLA and delivery sweeps
make web-dev        # Vite dev server with /api proxied to the API
```

For a single-process production-style run, `make web-build` and open the API address: it serves the public site at `/` and the application at `/app/`.

For website integrations, see the [public API guide](docs/website-api.md). The website channel provides visitor session/message endpoints for your own UI.

## Structure

- `services/api` wires the HTTP server: tenant API, WhatsApp webhook and the compiled frontend.
- `workers/worker` polls linked inboxes, runs published automations, generates reply drafts, sends SLA notifications and expires unfinished sends.
- `internal/httpapi` translates HTTP to application services and maps domain errors to responses.
- `internal/identity` maps Supabase users to app profiles and owns workspaces, membership, invite links and authorization.
- `internal/inbox` owns channel ingestion, contact resolution, conversation persistence and outbound send safety.
- `internal/workflows` and `internal/workflowbuilder` own automation definitions, the runtime and natural-language drafting.
- `internal/assistant` generates reply suggestions from published knowledge; `internal/inbox` applies send gates and records automatic outcomes.
- `internal/integrations` defines channel contracts and contains the IMAP/SMTP and WhatsApp Cloud adapters.
- `internal/web` serves the compiled frontend.
- `internal/platform` contains database, config, encryption, logging and migration utilities.
- `apps/web` is the TypeScript frontend (Vite, React): the public site and the application. See [frontend architecture](docs/architecture/frontend.md).
- `migrations` starts with the current-schema baseline; future schema changes are forward-only and append-only.

The platform is a modular monolith: the API and worker are separate processes that share code, the PostgreSQL database and adapter contracts. Adapters handle provider protocols; they never decide tenant access or write inbox rows.

## What it does today

- **Shared inbox.** Email over IMAP/SMTP (inbox and outbox linked and verified separately) and WhatsApp through Meta's Cloud API. Gmail and Microsoft mailboxes work when standard mail access is enabled; there are no native Gmail or Microsoft integrations yet.
- **Contacts.** Every inbound sender is resolved to a contact by normalised email address or phone number, and conversations are linked to that contact. Contacts entered by hand are matched by their first message.
- **Reply assistant.** Email and WhatsApp have independent `off`, `draft_only`, and opt-in `safe_auto` modes. Automatic factual answers must exactly match a cited published knowledge item; clarification must ask for one identified missing detail. When staff input is needed, the configured handoff is sent when the channel allows it and the conversation is escalated. Model confidence alone never authorizes a send.
- **Send safety.** Manual and automatic replies are recorded before the provider is called and use a stable request id, so worker retries cannot send the same reply twice. A send whose outcome is uncertain is marked for reconciliation; it is never resent automatically. WhatsApp free-text replies are rechecked against the 24-hour service window at reservation time.
- **Needs attention.** Phrase-based escalation rules assign a teammate and set an SLA; the worker notifies in the app when an SLA passes.
- **Automations.** Describe a rule in plain language to get a validated, editable draft; test it on sample messages; publish. Rules assign, escalate and create leads; they do not message customers. A paused automation does not act on messages that arrived while it was paused.
- **Team.** Owners invite teammates with single-use, expiring invite links and manage roles (owner, admin, agent). There is no email delivery; links are shared directly. Joining uses the link flow for both new and existing accounts.
- **Authentication.** Supabase owns account credentials, confirmation emails, password recovery and session refresh. Inquiry owns profiles, workspace membership and permissions. Password policy is configured in Supabase, with no extra application length rule.
- **Transactional email foundation.** Encrypted outbox with deduplication, leases, retries and dead letters; SES, SMTP and development console adapters. Signed SES bounce/complaint events suppress permanent bounces and complaints. Invite delivery and notification email are not connected yet; Supabase handles account confirmation and recovery separately.
- **Durable job queue foundation.** PostgreSQL-backed jobs support scheduled availability, idempotency keys, multi-worker leases with fencing tokens, exponential retries and dead-letter listing. Product sweeps still run from the worker tick and have not moved onto the queue yet.
- **Pipeline, knowledge, templates, analytics and workspace health** as described in the app.

Known limits are tracked in [docs/architecture/system.md](docs/architecture/system.md).

See the [table-by-table database and simplification review](docs/architecture/database-review.md)
and [integration and feature opportunities](docs/product/opportunities.md) for the
current schema, supported channels and recommended next product milestones.
