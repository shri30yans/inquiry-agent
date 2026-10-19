# Inquiry

An AI inquiry-handling agent for small service teams. Teams field customer inquiries over email, WhatsApp and a website widget; Inquiry answers the repetitive ones on the team's behalf and routes the rest to a shared inbox, so a person steps in only when needed.

Go modular monolith: one HTTP API, one background worker, one PostgreSQL database, with a React front end in the same repository.

![CI](https://github.com/shri30yans/inquiry-agent/actions/workflows/ci.yml/badge.svg)

## What it does

- **Channels** — inbound email over IMAP, replies over SMTP; WhatsApp through the Cloud API; a website messaging widget with origin-scoped visitor sessions.
- **Shared inbox** — one conversation list across channels, with contacts, notes, takeover and delivery tracking.
- **Handling policies** — account-owned policies that route each inbound message to exactly one path: a deterministic known-answer match runs before any AI; unmatched or unsafe messages follow the policy's human or alert behavior. Agents never run in parallel by default.
- **AI Agents** — versioned guidance, safety rules and a bounded tool loop. Output passes deterministic evidence and policy gates, and can be held for review instead of sent.
- **Message rules** — assign, escalate or create leads from inbound messages.
- **Knowledge** — records retrieved by the Agent, with review and gap tracking.
- **Analytics** — response, handling and delivery metrics per channel.

## Architecture

```
inbound → channel adapter → channelsync → conversations
                                        → handling (resolve one path)
                                          ├─ known answer → delivery
                                          └─ agent  → runtime (bounded tool loop)
                                                       → gated draft → delivery / review
delivery → reservation → provider send → outcome recorded
```

PostgreSQL is the queue and the source of truth: jobs are idempotent and DB-backed, and outbound sends record intent before the provider call so uncertain sends can be reconciled.

| Path | Responsibility |
| --- | --- |
| `services/api` | HTTP API, public website API, provider webhooks, built front-end serving |
| `workers/worker` | Job consumers and periodic email, inbox, Agent, delivery and cleanup work |
| `cmd/toolkit` | Operator CLI for migrations (kept separate from serving binaries) |
| `internal/app` | Composition roots for the API and worker |
| `internal/httpapi` | Transport, decoding, authorization wiring — no SQL, no business rules |
| `internal/accounts`, `identity`, `invites`, `presence` | Workspace accounts, access, team joins, teammate presence |
| `internal/conversations`, `contacts`, `leads` | Inbox, customer records, pipeline |
| `internal/channels`, `website`, `integrations` | Channel accounts, visitor messaging, provider adapters |
| `internal/handling`, `agents`, `runtime`, `knowledge` | Policy resolution, Agent lifecycle, tool loop, retrieval |
| `internal/delivery`, `channelsync`, `outbound`, `webhooks` | Reply reservation, ingestion orchestration, event delivery |
| `internal/workflows`, `workflowbuilder`, `templates` | Message-rule runtime, rule generation, reply templates |
| `internal/jobs`, `transactionalemail`, `notifications`, `analytics` | Queue, email outbox, alerts, metrics |
| `internal/platform` | Config, database, migrations, secrets, blobs, clock, IDs, observability (leaf package) |
| `apps/web` | React/Vite application and public landing site |
| `migrations` | Contiguous, forward-only SQL migrations `0001`–`0037` |

Domain packages own their rules and their repository. Dependencies point inward: a domain that needs another domain's behaviour declares a small interface at the point of use, and `internal/app` supplies the implementation. `docs/architecture/blueprint.md` is the reference.

## Requirements

Go 1.26, Node.js 24, PostgreSQL 17.

## Quick start

```sh
make setup          # creates local databases and a .env if missing
make deps           # download Go modules
make web-deps       # install front-end dependencies
make migrate-up     # apply migrations
make run-api        # API on :8080
```

In separate terminals: `make run-worker` and `make web-dev`. Vite proxies `/api` to `http://localhost:8080`. To serve the built front end from the API instead, run `make web-build` before `make run-api`.

`.env` needs `DATABASE_URL`, `SUPABASE_URL`, `SUPABASE_ANON_KEY` and a 32-byte base64 `APP_ENCRYPTION_KEY` (`openssl rand -base64 32`). See [getting started](docs/getting-started.md).

## Verification

```sh
make vet make test              # Go static analysis and unit tests
make web-check                  # front-end typecheck, lint, unit tests
make test-integration           # needs TEST_DATABASE_URL, a disposable *_test database
make web-build                  # production front-end bundle
node apps/web/e2e/browser-review.cjs   # screenshot review of the running UI
```

CI (`.github/workflows/ci.yml`) applies the full migration chain from an empty database, re-applies it to prove it is a no-op, then runs `gofmt`, `go vet`, unit tests, integration tests and `npm run check`. The integration command refuses anything but a local disposable database (`*_test`, `*_dev`, `*_local`, `*_ci`, `*_integration`).

## Known limits

- Not verified against live WhatsApp, email or LLM providers. Email is proven end to end against a loopback IMAP/SMTP server (`make test-email-flow`) with a scripted model; real mailbox providers and a real LLM have not been run.
- Handling policies and message rules are implemented; a general workflow runtime beyond message rules is not built.
- Knowledge records can store a source URL, but URL import is not built.
- Outbound sends record intent and provider outcome; an uncertain send requires reconciliation rather than an automatic retry.
- No vertical is locked in; positioning is based on the product brief, not on customer interviews at scale. Front end has not been screen-reader or cross-browser tested beyond Chrome.

Details in [roadmap](docs/implementation/roadmap.md) and [verification](docs/testing/verification.md).

## Further reading

[System architecture](docs/architecture/system.md) · [Data model](docs/architecture/data-model.md) · [Message flow](docs/architecture/message-flow.md) · [Agents and runtime](docs/architecture/agents-and-runtime.md) · [Automatic email replies](docs/email-autoreply.md) · [Website widget](docs/architecture/website-widget.md) · [Product routes](docs/product/information-architecture.md) · [Design system](docs/product/design-system.md)

## License

<!-- Fill in before making the repository public. Without a license, no one is granted the right to use or distribute this code. -->
