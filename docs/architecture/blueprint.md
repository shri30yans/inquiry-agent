# Architecture blueprint

This document records the architecture principles and their current implementation. For current package ownership and composition paths, see [system architecture](system.md).

## Principles

- Modular monolith, PostgreSQL as the shared source of truth, simple boundaries and explicit ownership.
- One canonical path and owner for each behavior; no compatibility aliases for replaced flows.
- Dependencies point inward. Transport decodes, authorizes, calls domain services and encodes. Domains own rules and persistence. Provider adapters implement contracts without importing domain packages. Platform utilities remain leaves.
- A domain that needs another domain declares a small port at the point of use; composition roots supply the implementation.
- Domain SQL belongs to the owning domain's repository file. Cross-domain reads use the owning domain's behavior, not direct reads of another domain's tables.
- Tenant identity, state transitions, idempotency and external delivery safety are enforced in code and schema where applicable.
- Keep functions, files and packages focused. Avoid speculative abstraction.

## Observed structural findings

| Finding from earlier rebuild review | Current status |
| --- | --- |
| HTTP transport contained SQL and persistence rules | Resolved: `internal/archtest` rejects persistence imports/query use in `httpapi` and scans its source for common SQL literal patterns. |
| A monolithic inbox package mixed website, conversation and delivery behavior | Resolved: current owners are `website`, `conversations` and `delivery`; no `internal/inbox` package remains. |
| Identity responsibilities shared one large package | Resolved: `internal/identity` owns Supabase assertion verification and authorization vocabulary; `internal/accounts` owns organizations, users, memberships and account sessions; `internal/invites` owns invitation links. |
| Runtime imported concrete contact and lead domains | Resolved: runtime declares contact and lead tool ports; `internal/app` supplies implementations. |
| Handling policy lacked a domain owner | Resolved: `internal/handling` owns response-policy resolution, known answers, routing, escalation and takeover decisions. |
| Layering had no automated check | Resolved in part: `internal/archtest` checks import edges, transport SQL, and SQL literals in domain files outside repository-named files. It does not check every design principle below. |
| API/worker wiring was spread across binaries and handlers | Resolved: `internal/app` provides API and worker composition; binaries load configuration, open infrastructure and start the resulting server/worker. |
| SQL for a domain was concentrated in its repository file | In progress: `archtest` now rejects SQL literals outside repository-named files. `channelsync` persistence and conversation ingestion, lifecycle, and system-message SQL are in repository files. Other domain files still fail this check, including conversation notes, delivery, handling, outbound worker, transactional email, website and workflows. |
| Domain-to-domain behavior used ports rather than direct imports | Partly resolved: `channelsync` now depends on conversation ingestion through a local port and its import allowlist is reduced to `conversations`. Other domains retain the explicitly listed edges in `internal/archtest`. |

## Current canonical message path

Email polling, WhatsApp webhook ingestion and website visitor requests normalize inbound messages into conversations. Contacts resolve channel identity. `handling` selects one path: takeover, routing rule, known answer, published Agent, or human. Agents use the bounded runtime and evidence checks. `delivery` reserves outbound intent, sends through a provider adapter, and records the result; uncertain sends require reconciliation. See [message flow](message-flow.md).

## Current schema rules

Tenant-scoped composite keys and foreign keys bind related records to one organization and channel/conversation context. Database checks and triggers constrain status fields, immutable snapshots, policy assignments, capture transitions and idempotency. Migrations are forward-only and append-only; use the next contiguous migration number. See [data model](data-model.md) for representative invariants.

## Enforcement boundary

`internal/archtest` is an AST/import test. It covers the restrictions documented in [system architecture](system.md); it does not prove security, business correctness, all SQL ownership, package size, external provider behavior or runtime performance. Go tests and integration fixtures cover additional behaviors, but neither architecture prose nor static checks replace those gates.
