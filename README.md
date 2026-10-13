# Inquiry

Inquiry is a shared workspace for small teams whose customers reach them by email and WhatsApp. Every message lands in one inbox, urgent ones get an owner and an SLA, the AI drafts replies from facts the business has approved, and a person sends every reply. Conversations, contacts, leads, knowledge and automations share one data model, and every outcome is recorded.

## Run locally

Prerequisites: Go 1.26+, Node 24+, PostgreSQL 17. See [Getting started](docs/getting-started.md) for database and provider setup.

```sh
make setup          # create databases and .env
make migrate-up     # apply the schema
make web-deps       # install frontend dependencies
make run-api        # API on APP_HTTP_ADDR (default :8080)
make run-worker     # mail sync, automations, reply drafts, SLA and delivery sweeps
make web-dev        # Vite dev server with /api proxied to the API
```

For a single-process production-style run, `make web-build` and open the API address: it serves the public site at `/` and the application at `/app/`.

## Structure

- `services/api` wires the HTTP server: tenant API, WhatsApp webhook and the compiled frontend.
- `workers/worker` polls linked inboxes, runs published automations, generates reply drafts, sends SLA notifications and expires unfinished sends.
- `internal/httpapi` translates HTTP to application services and maps domain errors to responses.
- `internal/identity` owns users, sessions, workspaces, membership, invite links and authorization.
- `internal/inbox` owns channel ingestion, contact resolution, conversation persistence and outbound send safety.
- `internal/workflows` and `internal/workflowbuilder` own automation definitions, the runtime and natural-language drafting.
- `internal/assistant` generates reply drafts from published knowledge.
- `internal/integrations` defines channel contracts and contains the IMAP/SMTP and WhatsApp Cloud adapters.
- `internal/web` serves the compiled frontend.
- `internal/platform` contains database, config, encryption, logging and migration utilities.
- `apps/web` is the TypeScript frontend (Vite, React): the public site and the application. See [frontend architecture](docs/architecture/frontend.md).
- `migrations` is the append-only PostgreSQL schema history.

The platform is a modular monolith: the API and worker are separate processes that share code, the PostgreSQL database and adapter contracts. Adapters handle provider protocols; they never decide tenant access or write inbox rows.

## What it does today

- **Shared inbox.** Email over IMAP/SMTP (inbox and outbox linked and verified separately) and WhatsApp through Meta's Cloud API. Gmail and Microsoft mailboxes work when standard mail access is enabled; there are no native Gmail or Microsoft integrations yet.
- **Contacts.** Every inbound sender is resolved to a contact by normalised email address or phone number, and conversations are linked to that contact. Contacts entered by hand are matched by their first message.
- **Reply drafts.** When enabled, the assistant drafts replies grounded in published knowledge and records which entries it used. It never sends; a person uses, edits or rejects each draft. Failed drafting backs off and stops after three attempts.
- **Send safety.** A reply is recorded before the provider is called and keyed by a browser-generated request id, so a repeated submission returns the original outcome instead of messaging the customer twice. A send whose outcome is uncertain is marked for a person to reconcile; it is never resent automatically.
- **Needs attention.** Phrase-based escalation rules assign a teammate and set an SLA; the worker notifies in the app when an SLA passes.
- **Automations.** Describe a rule in plain language to get a validated, editable draft; test it on sample messages; publish. Rules assign, escalate and create leads; they do not message customers. A paused automation does not act on messages that arrived while it was paused.
- **Team.** Owners invite teammates with single-use, expiring invite links and manage roles (owner, admin, agent). There is no email delivery; links are shared directly. Joining uses the link flow for both new and existing accounts.
- **Transactional email foundation.** Encrypted outbox with deduplication, leases, retries and dead letters; SES, SMTP and development console adapters. Signed SES bounce/complaint events suppress permanent bounces and complaints. Account recovery, invite delivery and notification email are not connected yet.
- **Pipeline, knowledge, templates, analytics and workspace health** as described in the app.

Known limits are tracked in [docs/architecture/system.md](docs/architecture/system.md).
