# System architecture

Inquiry is a Go modular monolith with an HTTP API, a background worker, PostgreSQL and a React web application. The API and worker use the same domain packages and database.

## Go modules and ownership

Ownership below follows the current `internal/` package list. `*_test.go` files are omitted from the package names.

| Package | Owns |
| --- | --- |
| `agents` | Agent drafts, immutable versions, activation, qualification fields, generation and reply drafts |
| `analytics` | Workspace analytics queries and service |
| `accounts` | Organizations, user accounts, memberships, authorization decisions, and account selection/session |
| `app` | API and worker composition roots; supplies concrete ports and dependencies |
| `archtest` | Static import/layering architecture checks |
| `channels` | Channel account settings, credentials and repository |
| `channelsync` | Thin email polling and WhatsApp inbound/status runner; conversation ingestion and delivery status are ports, with SQL in its own repository |
| `contacts` | Contacts, identities, attributes, tags, lifecycle, import and merge behavior |
| `conversations` | Ingestion, inbox, threads, notes, assignments, activity, saved views and read state |
| `delivery` | Reply reservations, provider sends, delivery state, attachments and reconciliation |
| `handling` | Response policies, routing, known answers, escalation, takeover and contact capture rules |
| `health` | Workspace health checks |
| `httpapi` | HTTP routes, authentication/authorization middleware, request decoding and response encoding; public widget transport is in `httpapi/widget` |
| `identity` | Supabase assertion verification, authenticated principals, roles and permission vocabulary |
| `invites` | Invitation link creation, preview, acceptance, revocation and invite persistence |
| `integrations` | Provider contracts and adapters: email, messaging and WhatsApp Cloud webhook adapter |
| `jobs` | PostgreSQL-backed background queue, leases and retries |
| `knowledge` | Approved knowledge items, search and unanswered-question records |
| `leads` | Lead lifecycle and repository |
| `notifications` | In-app notifications and escalation notifications |
| `outbound` | Outbound webhook endpoint, event and delivery management |
| `platform` | Database, migration, config, secrets, clock, IDs, blob store and observability utilities |
| `presence` | Organization-member availability status and fresh heartbeat queries |
| `runtime` | Provider-neutral bounded agent/tool loop, tool contracts, registry and evidence |
| `runtime/openai` | OpenAI model adapter for the runtime port |
| `scenarios` | Acceptance scenario fixtures and execution |
| `templates` | Saved email replies and WhatsApp template metadata |
| `transactionalemail` | Product email outbox, senders and SES event webhook |
| `web` | Compiled frontend serving and build checks |
| `website` | Website visitor sessions, signed identity claims, visitor messaging, contact capture and diagnostics |
| `workflowbuilder` | Message-rule generation and validation |
| `workflows` | Message-rule definitions, publication and current rule execution/runtime |

## Layering enforced by `internal/archtest`

`go test ./internal/archtest` parses non-test Go files under `internal` and checks imports. Its allowlist permits only the declared direct domain edges (including `accounts → identity`, `invites → identity`, `agents → runtime`, `conversations → contacts/handling`, `handling → delivery`, and the listed delivery/website edges; `channelsync` has only a `conversations` domain edge). `identity` has no domain dependencies; `accounts` and `invites` do not import one another. It rejects:

- `httpapi` imports of persistence/repository packages, concrete domain repositories, or use of `platform/db` query APIs; it also scans string literals in `httpapi` for common SQL forms.
- `platform/*` imports outside `platform/*`.
- `integrations/*` imports of domain packages.
- Domain imports of `httpapi`, unlisted domain-to-domain imports, and concrete repository types from another domain.
- SQL literals in domain non-test files unless the filename matches `*repository*.go` or `*_postgres*.go`.

This is an AST/import check, not a proof of all layering or business invariants. The SQL placement rule is active, and its remaining failures identify domain files that still need extraction. The current API composition root imports and wires multiple packages; it is not transport code.

## Composition roots

`internal/app.NewAPI` builds repositories and services, chooses configured model/provider implementations, and returns dependencies consumed by `internal/httpapi.New`. `services/api` loads config, opens the database, invokes that composition, mounts `/api/`, `/public/`, the web build, health and configured provider webhooks, then serves HTTP.

`internal/app.NewWorker` builds queue, email sync, delivery, automation, notification and optional agent services. `workers/worker` starts four job consumers and periodic scheduling. WhatsApp inbound is push-driven through the API webhook; the worker sweeps queued jobs and provider delivery events. Both processes share PostgreSQL.

## Request and worker paths

```mermaid
flowchart LR
  Browser[Web app or website visitor] --> API[services/api]
  Provider[WhatsApp or SES webhook] --> API
  API --> HTTP[internal/httpapi]
  HTTP --> Domains[internal domain services]
  Domains --> DB[(PostgreSQL)]
  Worker[workers/worker] --> Queue[jobs queue]
  Queue --> Sync[channelsync / workflows / agents / delivery]
  Sync --> DB
  Sync --> Providers[Email, WhatsApp, LLM adapters]
  Domains --> Web[internal/web]
```

The API handles authenticated workspace requests and public website requests. Email messages are polled by the worker; WhatsApp webhook events enter the API. The worker claims idempotent jobs and runs inbox processing, message rules, agent generation, delivery and cleanup sweeps. External outcomes are persisted before they are exposed as completed states.

Signed-in app tabs send a presence heartbeat every 60 seconds while visible. A member is available for handoff only when their explicit status is `available` and their heartbeat is no more than two minutes old. Presence is organization-scoped and readable by workspace conversation agents and owners.
