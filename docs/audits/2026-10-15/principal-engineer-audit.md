# Principal engineer audit — inquiry management platform

**15 October 2026 · audited the current working tree, including existing uncommitted changes.**

This is the **pre-refactor audit snapshot**: findings and feature statuses describe the tree inspected before the subsequent implementation authorized in this conversation. Source links now open the evolving working tree and may show the replacement implementation. See the [implementation and verification report](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/docs/audits/2026-10-15/implementation-and-verification.md) for fixes and remaining gaps. The original source observations, baseline schema catalog, and pre-change check results are retained here; do not treat every finding as still unfixed. The companion [correctness blueprint](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/docs/audits/2026-10-15/correctness-blueprint.md) specifies the new boundaries, transactions, invariants, and migration sequence. The [schema appendix](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/docs/audits/2026-10-15/schema-evidence.md) inventories every application column, constraint, index, trigger, function, and lexical Go consumer; the [machine-readable catalog](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/docs/audits/2026-10-15/schema-catalog.json) preserves that evidence.

## 1. Executive verdict

**There is a substantial, functioning application here, but its core cannot yet reliably coordinate ingestion, automation, human approval, sending, and delivery. It is suitable for a controlled demonstration after a focused correction pass; it is not ready for unattended customer messaging or a public production launch.**

The repository contains real IMAP/SMTP and WhatsApp Cloud implementations, durable message storage, tenant-aware authorization, contacts, leads, configurable workflows, a bounded model generator, and an operating PostgreSQL job queue. It is not just a mock UI. Existing Go, PostgreSQL integration, frontend, and build checks passed during this audit.

The most important defects cross otherwise plausible module boundaries. Manual approval checks a draft and later sends it; automatic sending claims it differently. Delivery events can arrive before their outbound message has a provider ID and then remain unprocessed. Customer replies can remain in a resolved conversation. Worker batch ordering does not guarantee automation completes before generation for each message. Fresh database migrations work while upgrades from the previous migration history do not have a verified path.

**The single architectural correction is to make one application layer own every state-changing command for a conversation, draft, and outbound message, backed by atomic transactions, database constraints, and durable jobs.** A new agent runtime would not resolve these failures.

Five most serious blockers:

1. **F01:** Human and automatic sending do not share an exclusive claim; a queued automatic draft can fail review/finalization constraints after a provider call.
2. **F02:** WhatsApp delivery correlation has no effective pending-event replay, and late events can regress delivery state.
3. **F03:** Inquiry lifecycle transitions are not derived consistently from inbound messages, sends, and handoffs.
4. **F04/F07:** Unattended replies can pass insufficient content checks or run before all applicable workflow decisions complete.
5. **F05/F06:** The replacement migration baseline lacks a verified legacy upgrade path, CI rollback is stale, and DDL/ledger recording are not atomic.

Ten highest-value fixes, in dependency order: unify send/review claims; persist an immutable send envelope; add callback replay and delivery transitions; centralize inquiry lifecycle; gate safe-auto using server-controlled eligibility; enforce per-message workflow/generation ordering and leases; repair migration compatibility/atomicity; repair authenticated downloads and auth-cache cleanup; paginate/refresh the inbox; expose a complete operational timeline and prove both channels with real accounts.

### Verification and limits

| Check actually run | Result and meaning |
|---|---|
| go test -count=1 ./... | Passed existing Go tests. |
| go vet ./... | Passed static analysis. |
| go test -race -count=1 ./... | Passed existing race-enabled tests; not proof of cross-process/SQL race safety. |
| apps/web: npm run check | Passed TypeScript, ESLint, 49 test files / 274 tests. |
| apps/web: npm run build | Passed production Vite build. |
| INTEGRATION=1 TEST_DATABASE_URL=postgres:///inquiry_audit_20261015_test go test -count=1 -tags=integration ./... | Passed against a newly created, isolated local PostgreSQL 17.11 scratch database. |
| PostgreSQL catalog inspection after integration fixtures | 36 application tables plus schema_migrations; 93 FKs; 144 indexes; 24 non-internal triggers; four application functions; no native enum types; zero RLS-enabled public tables. |

The audit traced the important backend/frontend execution paths and read all three current migrations. It did not manually inspect every style declaration or exhaustively prove every code path. No deployed environment, hosted Supabase settings/rows, production logs, real mailbox, real WhatsApp account, live LLM exploit, external delivery, or browser end-to-end session was verified. Frontend tests use mocked API boundaries. Provider implementations and simulated-provider integration tests establish capability, not live-service certification. The GitHub Actions workflow itself was inspected, not executed.

Production data was not queried or changed. Existing user edits/deletions were preserved. The scratch database remains available. This snapshot precedes the later authorized code changes, which are documented separately. No completion percentage is asserted.

## 2. Existing architecture

### Actual stack and repository map

| Area | Implemented stack / responsibility | Source |
|---|---|---|
| API | Go 1.26 modular application, standard HTTP routing, pgx/PostgreSQL | /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/go.mod, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/services/api/main.go, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/routes.go |
| Web | React 19, Vite 8, React Router, TanStack Query, TypeScript | /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/apps/web/package.json, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/apps/web/src/app/router.tsx |
| Authentication | Supabase Auth browser SDK; local JWT verification and application memberships in Go | /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/apps/web/src/shared/api/supabase.ts, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/identity/supabase.go, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/auth.go:16 |
| Workers | Separate executable sharing the same domain/database; four queue consumers plus periodic scheduling | /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/workers/worker/main.go |
| Email | Registered IMAP/SMTP adapter; TLS/auth, MIME parsing, cursors, sends, attachments | /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/integrations/email/imapsmtp/imapsmtp.go, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/email.go |
| WhatsApp | Official Cloud API adapter, signed webhook handling, outbound text/template operations, status decoding | /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/integrations/messaging/whatsappcloud/whatsappcloud.go, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/whatsapp.go |
| AI | Bounded OpenAI-compatible chat-completion; published knowledge retrieval, eight recent messages, structured draft; no model tools | /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/assistant/service.go, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/assistant/openai.go, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/assistant/repository.go |
| Rules | Validated JSON definitions, immutable published versions, simulations, persisted live runs/actions/traces | /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/workflows/definition.go, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/workflows/runtime.go, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/workflows/management_repository.go |
| CRM | Customers + contact identities; separate lead/opportunity lifecycle and event history | /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/contacts/service.go, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/leads/service.go |
| Infrastructure | PostgreSQL queue, local blob storage, credential encryption, structured logging, migrations | /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/jobs/queue.go, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/platform/blobstore/local.go, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/platform/secrets/secrets.go, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/platform/migrate/migrate.go |

**The frontend is not Next.js.** There is no demonstrated product requirement that justifies converting the working Vite application during this refactor. Resolve the intended-stack documentation mismatch explicitly.

### Actual execution paths

Email: scheduler → background_jobs account-sync job → EmailSyncer.SyncAccount → IMAP cursor fetch/MIME parse → transaction resolves customer/thread and stores conversation/message/attachment metadata → subsequent global inbox job runs workflows → assistant retrieves knowledge/history and creates draft → human HTTP send or AutomaticReplySender → SMTP → message/draft/conversation finalization. Generic SMTP acceptance establishes submission to a server, not delivery to a recipient.

WhatsApp: signed Meta webhook → adapter decodes events → WhatsAppIngestor resolves configured phone account → provider_events and inbound message/customer/conversation persist in one transaction → subsequent global inbox processing → draft or human reply → Cloud API → provider ID finalization → later signed status callbacks update delivery. There is no separate durable consumer that reliably retries unmatched callbacks.

The assistant never directly receives provider credentials and cannot directly send or execute shell/SQL tools. That is a useful boundary to retain. It can still generate unsafe content; a no-tool model is not automatically safe to send unattended.

Business writes are split between domain repositories, HTTP handlers, automatic-sender SQL, workflow actions, and ingestion SQL. Wiring is explicit; there is no evidence that a service locator or excessive dependency injection is the primary problem. Passing small DB, clock, provider, and generator interfaces is generally appropriate.

A separate transactional product-email subsystem includes SES/SMTP/console providers, outbox, delivery/suppression events, webhook, and sweeper. Its Queue.Enqueue has no production caller found in identity/HTTP/product flows. Supabase handles authentication mail. An implemented transport is not an implemented invitation/alert feature.

## 3. Feature completion matrix

“Complete and verified” below applies only to the stated bounded capability and local tests, not an entire production feature.

| Feature | Current implementation | Evidence | Status | Work remaining |
|---|---|---|---|---|
| Generic email ingestion | Real IMAP sync, durable cursor, MIME parse, deduplication | /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/email.go, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/integrations/email/imapsmtp/sync.go | Implemented but unverified | Real server validation; lifecycle/thread fixes; deployment scheduling. |
| Gmail API / Microsoft Graph | No native adapter/OAuth account flow | /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/integrations/email/registry.go, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/go.mod | Missing | Add only if these mailbox providers are launch promises; OAuth, cursor/delta renewal and recovery. |
| WhatsApp ingestion | Real signed Cloud API webhook and transactional persistence | /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/whatsapp.go, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/integrations/messaging/whatsappcloud/webhook.go | Implemented but unverified | Real Meta configuration, template/status/media cases and replay. |
| Message persistence and basic tenant-linked core FKs | Inbound dedupe, core org/account/conversation relationships | /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/migrations/0003_integrity_indexes_and_triggers.sql, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/tenant_integrity_integration_test.go | Complete and verified | Extend subordinate invariants; production data quality unknown. |
| Model execution | One bounded model request, knowledge/history and structured proposal | /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/assistant/service.go, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/assistant/openai.go | Implemented but unverified | Live eval set, claim/cancel/retry ownership, version/usage/error evidence. |
| Automatic response eligibility | Deterministic gate over model output; latest-message and takeover checks | /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/assistant/repository.go:459, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/automatic_replies.go:114 | Fundamentally flawed | Replace sensitive clarification gate; refresh evidence; unify dispatch claim. |
| Outbound email | Real SMTP with reserved message row and ambiguous-outcome handling | /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/replies.go, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/integrations/email/imapsmtp/send.go | Partially implemented | Immutable envelope, consistent recipient/thread ID, shared draft claim and live proof. |
| Outbound WhatsApp | Real free text within service window and saved template references | /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/replies.go:130 | Partially implemented | Provider-confirmed template schema/status, delivery replay/order, live proof. |
| Delivery visibility | Submitted/accepted/unknown/failure and WhatsApp callback states | /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/outbound.go, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/whatsapp.go:232 | Partially implemented | Monotonic transitions, correlation replay, truthful email wording and reconciliation. |
| Saved email replies | Tenant-scoped editable subject/body CRUD and composer insertion | /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/email_reply_templates.go, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/apps/web/src/features/templates/EmailRepliesSettings.tsx | Partially implemented | Variables, preview, validation and explicit version snapshot on use. |
| WhatsApp templates | Local name/locale/body-parameter metadata and actual send request | /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/templates.go | Partially implemented | Import provider approval/status/components; provider locale validation. Local rows are not approval. |
| Workflow editor and publication | Configurable all/any text conditions, then/else actions; published versions | /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/workflows/definition.go, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/apps/web/src/features/automations/AutomationsPage.tsx | Partially implemented | Status/priority/review/reply actions, ordering semantics and processing barrier. |
| Workflow simulations/history | Deterministic evaluator and stored traces; database actions transactional with run | /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/workflows/runtime.go, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/workflows/runtime_integration_test.go | Complete and verified | Broader action set and concurrency/recovery tests; preserve existing bounded model. |
| Unified inbox | Real lists/thread/composer, filters, saved views | /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/conversations.go, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/apps/web/src/features/inbox/queries.ts | Partially implemented | Reopen lifecycle, pagination, stationary refresh and complete history. |
| Inquiry status/priority/resolution | Manual status, assignee, takeover, escalation/SLA; no conversation priority | /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/conversations.go:194, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/migrations/0002_domain_tables.sql | Fundamentally flawed | Central event transitions; priority; waiting/reopen/resolve semantics. |
| Assignment | Tenant-membership FK, manual and workflow assignment, history rows | /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/escalation.go, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/workflows/runtime.go | Partially implemented | Unified commands, timeline, explicit conflict/precedence semantics. |
| Human review/edit/approve/reject | Draft UI and send/reject endpoints | /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/assistant.go, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/replies.go (pre-refactor FinishDraft) | Fundamentally flawed | Atomic review/claim/cancel, attribution, edit snapshots, stale-version rejection. |
| Contacts/CRM | Actual contact identities, tags, custom fields and merge behavior | /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/contacts/service.go, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/apps/web/src/features/contacts/ContactDirectory.tsx | Partially implemented | Shared lead-contact identity, lifecycle correctness and full customer inquiry view. |
| Leads | Persistent opportunities, stages, events, conversation relationship | /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/leads/postgres_repository.go | Partially implemented | Customer FK; consistent identity updates and optional inquiry-to-opportunity semantics. |
| Conversation audit/agent explanation | Typed events plus security audit and workflow trace, but incomplete thread projection | /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/conversations.go, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/assistant/repository.go | Partially implemented | Unified timeline including failures, actor, policy/evidence versions, send correlation. |
| Authentication | Verified Supabase tokens; issuer/audience/algorithm checks and fresh app memberships | /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/identity/supabase.go, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/identity/supabase_test.go | Complete and verified | Hosted configuration/revocation expectations; browser cache reset; real user flow. |
| Tenant isolation | Scoped HTTP queries, membership roles, many composite FKs; Data API revokes | /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/identity/authorization.go, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/migrations/0003_integrity_indexes_and_triggers.sql | Partially implemented | Scoped deployed grants/private schema; remaining composite FKs; active-tenant enforcement. |
| Email attachments | Stored MIME files/upload, metadata, scoped API streaming | /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/attachments.go, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/attachments.go | Partially implemented | Bearer-auth download, visible omission, shared durable storage and deployment proof. |
| WhatsApp media | Adapter media API exists; inbox records limited metadata | /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/integrations/messaging/whatsappcloud/media.go, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/whatsapp.go | Partially implemented | End-to-end media persistence/DTO/rendering or accurately label unsupported content. |
| Background recovery | Durable PostgreSQL jobs, leases, retries, dead state and sweeps | /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/jobs/queue.go, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/workers/worker/main.go | Partially implemented | Per-message claim/order, bounded runtime/renewal, callback replay and fairness. |
| Product invitation/alert emails | Outbox/provider/suppression infrastructure with no product enqueue caller found | /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/transactionalemail/email.go | Partially implemented | Choose scope; wire actual producer or remove unused subsystem as a coordinated change. |
| Deployment and operations | Config validation, health/logging, local setup, CI | /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/platform/config/config.go, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/.github/workflows/ci.yml | Partially implemented | Upgrade path, deployment runbook/manifests, blob durability, restore drill and live E2E. |

## 4. Critical findings

Severity describes customer/security impact. “Before launch” refers to a real customer pilot unless a narrower scope is stated. Evidence below is source-derived unless explicitly described as test-verified. These are not claims that a live incident was reproduced.

### F01 — Critical: human and automatic sends can claim the same draft; review can fail after send

**Where:** /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/replies.go:84, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/replies.go:75, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/replies.go:113, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/replies.go (pre-refactor FinishDraft), /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/assistant.go:137, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/automatic_replies.go:114; drafts CHECK **drafts_auto_reply_queue_requires_proposed** in /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/migrations/0002_domain_tables.sql.

**Problem/evidence:** DraftAvailable is a separate read. Reserve deduplicates a client request ID, not exclusive ownership of the draft. Different clients can pass the availability check and reserve different messages. The automatic sender has its own locking/claim path. FinishDraft is later and unconditional on prior draft status; it does not set reviewed_by or preserve human-edited attribution. A queued/sending automatic draft must remain proposed by schema CHECK, but reject and manual finalization change only status. That can cause rejection to fail, or finalization to fail after the provider has already sent.

**Impact:** Duplicate customer contact, rejected drafts remaining eligible, ambiguous HTTP failures after a successful send, and inaccurate human history. **Fix:** One transactional command for approve/reject/dispatch, lock conversation then draft, compare expected revision/latest inbound, claim once, clear/cancel queued work atomically, record reviewer and immutable body/envelope before any provider I/O. Both senders call it. Use a partial unique draft-to-send constraint; request IDs alone are insufficient. **Before launch: yes.**

### F02 — High: unmatched WhatsApp delivery callbacks are stranded and states can regress

**Where:** /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/whatsapp.go:65, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/whatsapp.go:232, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/workers/worker/main.go:281.

**Problem/evidence:** A status callback arriving before provider_message_id is finalized is stored as received with “waiting for outbound message row.” No durable replay consumer was found. It is reconsidered only if an identical provider webhook arrives again; a 200 response makes redelivery unsuitable as a recovery mechanism. updateDelivery overwrites delivery_status and delivery_checked_at without an allowed-transition or freshness condition; read followed by delayed sent can move backward. An authoritative callback does not clear reconcile_required.

**Impact:** “Was it delivered?” becomes unreliable. **Fix:** Process durable provider events through replayable jobs, correlate after finalization, use provider-aware status transitions and event times, preserve raw events/error history, and clear uncertainty only on sufficient authoritative evidence. Do not use a naive rank that treats every failed state as progress. **Before launch: yes for WhatsApp.**

### F03 — High: inquiry state does not follow customer activity

**Where:** /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/email.go:195, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/whatsapp.go:159, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/replies.go:210, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/conversations.go:194.

**Problem/evidence:** Existing-thread inbound upserts update timestamps/counts without consistently reopening resolved/archived/waiting_customer conversations. Successful reply finalization updates counters without moving the inquiry to waiting_customer. Assistant selection expects open. Conversation priority is absent; escalation rule priority controls rule order instead.

**Impact:** New customer requests disappear from attention queues or never receive automation. **Fix:** Central ReceiveInbound, RecordSendOutcome, TakeOver, Resolve and Reopen commands with explicit lifecycle policy. For archived threads, explicitly choose reopen or a linked new inquiry; never silently ignore the decision. Add small structured priority and deterministic timeline events. **Before launch: yes.**

### F04 — High: “safe-auto” content eligibility is not a sufficient safety boundary

**Where:** /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/assistant/repository.go:459, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/assistant/repository.go:432, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/assistant/repository.go:376, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/automatic_replies.go:114.

**Problem/evidence:** Clarification eligibility checks one question mark, a final question mark and one model-supplied missing-detail string contained in its model-supplied reply. A request for an OTP/password/card credential can satisfy these checks. That is a code-level counterexample, not a live prompt-injection reproduction. Grounded answers can be normalized substrings of a published fact; omission of surrounding qualifications is possible. Sender claim rechecks channel/policy/latest inbound/takeover but does not revalidate cited knowledge publication/expiry/supersession.

**Impact:** Sensitive or misleading automatic replies are possible despite “safe” naming. **Fix:** Review-only by default. For unattended clarification, server-controlled allowlisted fields with fixed approved question templates. For unattended answers, explicit approved answer units and current evidence/policy versions, not arbitrary substrings or model confidence. Treat user messages and retrieved text as untrusted input; retain no-tool model boundary. **Before launch: yes if automatic sending is offered; review-only can defer broader autonomous capability.**

### F05 — High: fresh baseline and legacy deployment history are incompatible; CI rollback is obsolete

**Where:** /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/migrations/0001_extensions_and_functions.sql, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/migrations/0002_domain_tables.sql, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/migrations/0003_integrity_indexes_and_triggers.sql, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/platform/migrate/migrate.go:231, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/.github/workflows/ci.yml.

**Problem/evidence:** The current working tree replaces the old 0001–0041 chain with three different baseline files. Runner.up correctly refuses changed checksums for applied versions. Existing deployments therefore cannot just run the replacement baseline. CI still runs up 14, down 3, up 14; current migrations have no down files and Down refuses that rollback. This failure is inferred directly from runner/workflow behavior; GitHub CI was not run.

**Impact:** New local DB tests can pass while upgrades/CI fail. **Fix:** Establish whether legacy databases exist. Preserve their applied history and supply non-destructive forward upgrades; define a separately tested fresh bootstrap path. Replace obsolete rollback smoke tests with representative upgrade and restore tests. Do not “fix” by editing checksums or dropping a live schema. **Before launch: yes for any existing database; verify absence rather than assume.**

### F06 — High: schema changes and migration ledger writes are not atomic

**Where:** /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/platform/migrate/migrate.go:270, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/platform/migrate/migrate.go:289.

**Problem/evidence:** applyOne commits migration SQL; up then separately calls record. A crash/record failure leaves committed DDL without schema_migrations evidence, so retry may conflict with existing objects.

**Fix:** Commit DDL plus ledger row in the same transaction under the existing migration lock. Explicitly segregate any future nontransactional DDL. **Impact:** Prevents incomplete deployments and manual repair. **Before launch: yes.**

### F07 — High: global worker batch ordering is not a per-message processing guarantee

**Where:** /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/workers/worker/main.go:193, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/workers/worker/main.go:239, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/workers/worker/main.go:281, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/workflows/runtime.go:69, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/assistant/repository.go, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/jobs/queue.go.

**Problem/evidence:** Multiple time-bucket inbox jobs may overlap across four consumers. Each runs at most 50 workflow-message pairs, then generates five drafts and sends five. A single job’s call ordering does not establish that every workflow for a given source message completed. Assistant candidates have no exclusive generation claim; final draft uniqueness can stop duplicate rows but not duplicate model calls. Job claims use five-minute leases without worker Extend/heartbeat; only email sync has a clear three-minute per-job timeout.

**Impact:** Auto replies before required escalation, duplicate paid generations, stale workers, starvation under backlog. **Fix:** Use existing jobs per message/stage, stable business dedupe keys, snapshot applicable workflow versions, complete a message’s policy phase before generation, bound runtime below lease or renew, and fence DB finalization by lease token. An expired send lease must not cause blind resend. **Before launch: yes for autonomous/multiworker processing.**

### F08 — High: browser attachment downloads omit bearer authorization

**Where:** /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/apps/web/src/features/inbox/thread/MessageAttachments.tsx, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/apps/web/src/shared/api/client.ts, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/auth.go:16.

**Problem/evidence:** The UI uses a normal anchor to a protected attachment route. The API requires Authorization: Bearer; only fetch helpers attach it. A browser navigation cannot supply that header. **Fix:** Authenticated blob fetch, object URL, revoke after use; preserve filename/limits. Do not put access tokens into download URLs. **Before launch: yes for attachment support.**

### F09 — High: outbound email identity/threading is incomplete and manual/auto recipients differ

**Where:** /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/integrations/email/imapsmtp/send.go:90, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/replies.go:54, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/replies.go:210, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/automatic_replies.go, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/email.go:195.

**Problem/evidence:** SMTP generates the RFC Message-ID inside the adapter after reservation. Finalizers save it only as provider_message_id, while inbound threading searches internet_message_id. Outbound rows omit complete recipient/sender/thread metadata. Manual Target selects From; auto claim respects Reply-To. Reusing a request ID is not checked against the full payload. A crash can lose the generated RFC identifier needed for reconciliation.

**Impact:** Misaddressed contact-form replies, fragmented history and inadequate recovery evidence. **Fix:** One envelope builder shared by all send paths; persist account, recipients, headers, RFC ID, body/hash, attachment snapshot, actor and source context before network I/O. Bind idempotency keys to the full canonical payload. **Before launch: yes for email.**

### F10 — High: tenant configuration can control network destinations without a production egress boundary

**Where:** /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/channels.go:183, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/channels.go:335, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/integrations/messaging/whatsappcloud/settings.go:53, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/integrations/email/imapsmtp/settings.go.

**Problem/evidence:** WhatsApp accepts arbitrary HTTPS base_url and loopback HTTP for tests; handlers do not apply the same strict settings normalization as email. Generic mail intentionally accepts user-supplied hosts without a demonstrated private-network/DNS egress policy. This is an authenticated tenant-admin SSRF/credential-routing risk, not a proven cross-tenant exploit.

**Fix:** Pin production Meta hosts/version policy; allow test endpoint injection only in constructors/test config. Reject unknown WhatsApp settings and credential-like settings keys. For generic mail, enforce an explicit deployment egress policy that blocks private/link-local/metadata destinations unless deliberately supported by a trusted installation. **Before launch: yes for public multi-tenant hosting.**

### F11 — High: tenant defense is strong in core tables but incomplete in subordinate relationships

**Where:** /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/migrations/0003_integrity_indexes_and_triggers.sql, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/tenant_integrity_integration_test.go.

**Problem/evidence:** Conversations/messages/customers have useful composite tenant FKs. Several drafts/assignment/escalation/reconciliation/template/notification/attempt relationships instead have independent org and object FKs, allowing inconsistent tenant combinations at the database boundary. Workflow current_version links org/version without asserting same workflow; runs and attachments do not fully assert same conversation for related messages. No HTTP cross-tenant read exploit was established.

**Fix:** Add selective composite tenant and ownership constraints after data-quality checks, including workflow/version ownership and source-message conversation. Retain tenant predicates in queries. **Before launch: yes for multi-tenant writes; phase safe index/constraint validation for existing data.**

### F12 — High: Supabase isolation depends on unverified deployment grants; revocations are overly broad

**Where:** /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/migrations/0003_integrity_indexes_and_triggers.sql:1986, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/auth.go, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/identity/authorization.go.

**Problem/evidence:** Zero RLS tables does not prove public exposure: migration revokes Data API roles and browser application data goes through Go. However the SQL revokes privileges on all public tables/functions from anon/authenticated/service_role and changes defaults. In a shared Supabase public schema, this can affect unrelated objects or extension functions. Actual hosted grants, owner role and Data API configuration were not inspected.

**Fix:** Dedicated application schema and restricted backend role, or rigorously scoped grants with verification; disable unused Data API exposure or limit exposed schemas. If any browser Data API access is introduced, require corresponding grants and RLS. Test effective permissions as actual roles in staging. **Before launch: yes for hosted deployment verification.**

### F13 — Medium: suspension is modeled but not consistently enforced

**Where:** /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/identity/service.go:259, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/identity/service.go:395, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/workers/worker/main.go:193.

**Problem/evidence:** RequireActiveOrganization has no production caller found. Authorize checks membership/role, and worker account scheduling checks account active, not organization active. **Fix:** Enforce organization lifecycle at command/job claim boundaries with explicit permitted account-management exceptions. **Before launch: yes if suspension is represented as a security/operational control; otherwise remove that promise.**

### F14 — Medium: inbox freshness/pagination and full timeline do not meet operational needs

**Where:** /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/conversations.go:18, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/conversations.go:18, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/apps/web/src/features/inbox/queries.ts, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/apps/web/src/app/queryClient.ts, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/assistant/repository.go.

**Problem/evidence:** Inbox stops at 200 rows without pagination; thread history and knowledge lists are unbounded. Focus/mutation/manual refresh does not update a continuously open stationary inbox. Thread API returns messages, proposed drafts and latest escalation, not the full assignment/reconciliation/review/agent-failure history. Assistant attempt rows capture limited failure information, not a full versioned execution record.

**Fix:** Cursor pagination and bounded thread pages; lightweight visible-tab polling first; unified timeline projection over existing history sources; persist safe reason codes, model/prompt/policy/evidence versions and usage. Never expose or require private model chain of thought. **Before launch: yes for a useful pilot, scalable query work proportional to traffic.**

### F15 — Medium: history truncation can discard content; failed outbound is treated as a model answer

**Where:** /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/assistant/repository.go:172.

**Problem/evidence:** For long bodies, a constructed quoted JSON validity loop escapes quotes but not newlines/backslashes, repeatedly deleting bytes until JSON becomes valid. A long multiline message may lose almost all useful content. History includes outbound rows regardless of whether sending succeeded, queued or is unknown.

**Fix:** Direct UTF-8 safe bounded truncation and an explicit history projection that distinguishes sent customer-visible text from failed/uncertain attempts. **Before launch: yes for generation quality.**

### F16 — Medium: advertised template/media support exceeds verified product behavior

**Where:** /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/templates.go:38, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/replies.go:211, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/integrations/messaging/whatsappcloud/media.go, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/whatsapp.go, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/contracts.go.

**Problem/evidence:** A local WhatsApp row records user-entered name/locale/count; there is no Meta approval/status import. Locale validation requires xx_YY and rejects valid provider language codes such as en. Adapter media capability does not yield a complete inbox media DTO/rendering flow. Saved email replies insert literal text without a variable engine/version model.

**Fix:** Distinguish local references from provider-verified templates; import components/status/locale and preview actual parameters. Derive user-facing capability from the whole product path. Persist unsupported-message placeholders visibly. **Before launch: yes for claims/status wording; complete rich-media support can be explicitly deferred.**

### F17 — Medium: external signout can retain prior-user query data

**Where:** /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/apps/web/src/app/main.tsx, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/apps/web/src/app/queryClient.ts, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/apps/web/src/features/session/useSession.ts.

**Problem/evidence:** SIGNED_OUT and generic 401 handling clear only sessionKey. Explicit useLogout clears more, but externally triggered signout/user switches can retain business query data in memory. No live cache disclosure was reproduced. **Fix:** Cancel queries and clear all user-scoped cache on auth identity change, then rebuild the authenticated scope; key by user/workspace where appropriate. **Before launch: yes on shared browser/workstation flows.**

### F18 — Medium: CRM identity is duplicated across leads and contacts

**Where:** /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/migrations/0002_domain_tables.sql, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/leads/postgres_repository.go, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/contacts/postgres_repository.go.

**Problem/evidence:** Leads retain independent name/email/company and no customer_id. A contact edit/merge has no guaranteed identity link for the opportunity. **Fix:** Keep lead lifecycle separate but link to customer with composite tenant FK; decide which copied values are immutable historical snapshots. **Before launch: pilot may defer with honest product scope; required for coherent CRM.**

### F19 — Medium: SLA notification keys and audit deletion semantics need correction

**Where:** /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/notification_repository.go, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/migrations/0001_extensions_and_functions.sql:5, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/migrations/0003_integrity_indexes_and_triggers.sql.

**Problem/evidence:** SLA dedupe key is conversation-based, suppressing future escalation alerts for the same recipient/conversation; an escalation can be marked notified when no eligible recipient exists. Audit rows have ON DELETE CASCADE from organizations but an append-only delete trigger can block that cascade.

**Fix:** Dedupe on escalation occurrence and recipient; mark notification completion according to actual delivery/eligible recipient policy. Define archive/retention/erasure explicitly rather than promise arbitrary tenant deletion. **Before launch: yes if SLA/deletion commitments are made.**

### F20 — Medium: attachment omission and deployment durability are incomplete

**Where:** /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/integrations/email/imapsmtp/parse.go, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/attachments.go, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/email.go, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/platform/blobstore/local.go.

**Problem/evidence:** Oversized MIME attachments can be skipped in the parser; parse notes do not become visible inbox records. Local blob storage requires API/worker to share persistent storage and backup lifecycle; no deployed storage contract was verified.

**Fix:** Persist omission metadata and visible reason; enforce download/render size/content rules. A single-host durable volume is sufficient initially if shared and restored correctly; use object storage when topology needs it. **Before launch: yes for durable attachment claims.**

### F21 — Low: documentation and speculative infrastructure obscure the actual system

**Where:** /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/README.md, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/docs/architecture/database-review.md, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/transactionalemail/email.go, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/integrations/email/registry.go, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/integrations/messaging/registry.go.

**Problem/evidence:** Some docs call jobs a foundation although workers use them, overstate never-duplicate delivery, describe relationships absent in SQL, and count 27 triggers versus 24 actual. Provider registries and broad transport contracts support more combinations than current product paths. That alone does not make them dead code.

**Fix:** Rewrite operational claims around tested guarantees; collapse only wrappers with demonstrated single-use/no-policy value. Keep adapters where they isolate real provider behavior. Defer optional product-email transport if product scope excludes it, but remove worker/config/webhook/tests together. **Before launch: accurate documentation yes; aesthetic cleanup no.**

### Why these issues happened

The source supports architectural causes, not conclusions about individual engineers:

- **The rules have no single owner.** HTTP, ingestion, workflow SQL and automatic sender each mutate the same rows differently.
- **Local validity was mistaken for end-to-end validity.** A draft CHECK is useful, but reject/send commands do not carry the matching state transition.
- **Idempotency was scoped to HTTP requests instead of business intent.** Different request IDs can represent the same draft approval.
- **Call order was mistaken for durable processing order.** One batch executes in sequence; the system as a whole has competing workers and partial batches.
- **Tests exercise components and happy paths more strongly than interleavings and failure windows.** A clean race detector does not find database races across transactions/processes.
- **Cross-cutting changes lacked representative integration gates.** Bearer auth changed transport requirements for native download links; a new baseline left old CI/upgrade assumptions.
- **Product states were added without one explicit transition model.** Timestamps/statuses/events remain individually plausible while the inquiry itself becomes incoherent.

The remedy is fewer independently writable state paths plus stronger executable invariants. More mocks, a generic agent framework, or a rewrite into microservices would preserve the same failure modes.

## 5. Database simplification report

### What the catalog actually says

All migrations were inspected: /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/migrations/0001_extensions_and_functions.sql, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/migrations/0002_domain_tables.sql, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/migrations/0003_integrity_indexes_and_triggers.sql. There are 36 application tables. There are no separate ticket, task, inquiry, agent graph or generic event-bus tables to delete.

The [schema appendix](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/docs/audits/2026-10-15/schema-evidence.md) is exhaustive at the object level. Counts include constraint-backed indexes and extension-related types only as indicated. Four application functions are set_updated_at, audit_events_is_append_only, knowledge_items_build_search_vector and workflow_versions_protect_published. The other public routines belong to extensions. The 24 triggers are ordinary update bookkeeping plus audit immutability, knowledge search-vector maintenance, and published-workflow protection. There is no demonstrated need to move these simple integrity functions into Go.

### Every application table: purpose, consumers, overlap and action

Consumer links below identify the main real module; the appendix enumerates all non-test Go file references.

| Table | Purpose and actual consumers | Overlap / necessity | Recommended action |
|---|---|---|---|
| organizations | Tenant settings/lifecycle; /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/identity/repository.go | Essential | Retain; enforce lifecycle. |
| users | App profile linked to Supabase identity; /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/identity/repository.go | Distinct from provider Auth records | Retain; no parallel password/session subsystem. |
| organization_memberships | Tenant role and membership state; /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/identity/repository.go | Essential many-to-many boundary | Retain. |
| workspace_invitations | Hashed/expiring membership offers; /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/identity/invitelinks.go | Distinct from membership acceptance | Retain; product email producer is separate scope. |
| audit_events | Security/administrative audit; /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/identity/repository.go | Not a replacement for customer timeline | Retain; explicit retention/deletion contract. |
| channel_accounts | Connected channel/inbox + direction/settings/health; /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/channels/repository.go | Appropriate inbox boundary | Retain; current one-account-per-conversation assumption documented. |
| channel_credentials | Encrypted provider secret material; /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/channels/repository.go | Separation prevents accidental settings exposure | Retain; scope/AAD/rotation improvements as needed. |
| provider_sync_state | IMAP/provider cursor state; /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/email.go | Different from jobs/events | Retain; extend for native provider cursors. |
| provider_events | Raw signed webhook dedupe/replay ledger; /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/whatsapp.go | Not a job queue replacement | Retain; actually consume pending events. |
| customers | Canonical contact profile; /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/contacts/postgres_repository.go | Essential CRM entity | Retain. |
| customer_identities | Multiple email/phone identities per customer; /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/customers.go, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/contacts/postgres_repository.go | Necessary multichannel identity | Retain; never infer identity from display name alone. |
| conversations | Inquiry lifecycle, originating channel, ownership; /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/conversations.go | Already serves inquiry/ticket role | Retain; no extra inquiry table. Add revision/priority/transition rules. |
| messages | Durable inbound/outbound customer-visible records and send intent; /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/replies.go, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/email.go | Sent content differs from a proposed draft | Retain; immutable outbound envelope + state transitions. |
| message_attachments | Blob ownership/staging/status; /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/attachments.go, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/attachments.go | Not arbitrary JSON metadata | Retain; enforce same-conversation ownership and durability. |
| drafts | Generated proposal, evidence, review/auto state; /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/assistant/repository.go, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/automatic_replies.go | Proposal differs from actual send | Retain; simplify competing state dimensions and enforce one dispatch claim. |
| assistant_channel_policies | Tenant/channel configuration; /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/assistant.go, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/assistant/repository.go | Essential policy boundary | Retain; version policy used by decisions. |
| assistant_draft_attempts | Bounded generation retries/errors; /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/assistant/repository.go | Overlaps generation job attempts | Consolidate into generation jobs only once jobs own claim/retries and evidence. |
| background_jobs | Durable claims, schedules, retries, dead state; /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/jobs/queue.go | Essential simple orchestration | Retain; per-message jobs and fenced finalization. |
| conversation_assignment_events | Ownership history; /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/escalation.go | Same timeline family, different security purpose than audit | Retain initially; expose via timeline. Optional later typed conversation_events consolidation. |
| escalation_rules | Legacy phrase/assignment/SLA rules; /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/escalation.go | Overlaps current workflow conditions/actions | Migrate to workflows with explicit priority/first-match equivalence, then remove old engine/table. |
| conversation_escalations | Handoff/SLA occurrences; /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/escalation.go, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/workflows/runtime.go | Historical occurrences matter | Retain; explicit resolution/notification semantics. Do not claim existing resolution fields. |
| delivery_reconciliation_events | Human decisions on unknown sends; /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/outbound.go | Distinct evidence for irreversible actions | Retain; show actor/reason in timeline. |
| notifications | Per-user alert/read state; /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/notification_repository.go | UI state not same as escalation occurrence | Retain; correct dedupe and no-recipient behavior. |
| email_reply_templates | Editable tenant saved email text; /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/email_reply_templates.go | Different lifecycle from Meta approval | Retain separately; variables and render snapshots. |
| message_templates | Account-scoped WhatsApp provider template reference; /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/templates.go | Provider-owned approval/components | Retain separately; sync provider truth. |
| knowledge_items | Approved source facts, lifecycle/search; /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/knowledge/repository.go | Needed for bounded grounded responses | Retain; immutable approved version/content hash. |
| knowledge_events | Knowledge changes/approval history; /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/knowledge/repository.go | Domain evidence, not redundant security log | Retain while approval history required; timeline/read consumer can improve. |
| workflows | Stable workflow identity, activation/current version; /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/workflows/management_repository.go | Essential configuration | Retain. |
| workflow_versions | Immutable published definitions; /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/workflows/management_repository.go | Valid separate lifecycle | Retain; enforce workflow ownership in current-version FK. |
| workflow_runs | Simulation/live snapshots, conditions/action outcomes; /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/workflows/runtime.go | Not interchangeable with queue retry metadata | Retain; use stable event/version keys and timeline. |
| leads | Opportunity lifecycle; /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/leads/postgres_repository.go | Contact details duplicated, but opportunity distinct | Retain; link customer; copied snapshots explicitly labeled. |
| lead_events | Stage/owner/creation history; /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/leads/postgres_repository.go | Required opportunity history | Retain; project into customer/inquiry view when useful. |
| saved_views | Per-user workspace inbox filters; /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/savedviews/repository.go | Small useful persisted preference | Retain; bounded validated JSON. |
| transactional_email_outbox | Product mail send intent; /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/transactionalemail/email.go, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/transactionalemail/email.go | Transport exists; product producers missing | Defer/remove as one subsystem if invitations/alerts are out of scope; otherwise wire real producers. |
| transactional_email_events | SES/provider transport history; /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/transactionalemail/sns_webhook.go | Necessary if product mail exists | Same coordinated decision; preserve rows/retention before dropping. |
| transactional_email_suppressions | Bounce/complaint opt-out; /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/transactionalemail/email.go, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/transactionalemail/sns_webhook.go | Required delivery hygiene if subsystem used | Retain with subsystem, not an independent “unused table” deletion. |

schema_migrations is infrastructure, not a 37th product entity.

### Schema judgment and smallest coherent target

**36 tables is not inherently too many.** Roughly the right distinctions exist for a multitenant communication product with knowledge approval, workflows, opportunities and delivery recovery. The excess is concentrated in a second rule engine, a product-email subsystem without producers, and retry state split across assistant attempts/jobs. Removing correctness history to hit a table target would be harmful.

Conditional reduction: migrating escalation_rules and assistant_draft_attempts saves two; deferring all three transactional-email tables saves another three. That yields approximately **31 application tables**, not a mandate. If product email is required, approximately 34 is coherent. A later conversation-event consolidation is optional and must preserve FKs, structured query needs, actor/evidence and retention; it is not needed to fix the launch blockers.

Recommended relationships:

~~~
Organization ──< Membership >── User
      │             └── Invitations / security AuditEvents
      ├──< ChannelAccount ── Credentials / SyncState / ProviderEvents
      ├──< Customer ──< CustomerIdentity
      │       ├──< Conversation >── ChannelAccount
      │       │       ├──< Message ──< Attachment
      │       │       ├──< Draft ──(at most one dispatch)──> Message
      │       │       └── Assignment / Escalation / Reconciliation history
      │       └──< Lead ──< LeadEvent
      ├── AssistantPolicy / KnowledgeItem ──< KnowledgeEvent
      ├── Workflow ──< WorkflowVersion ──< WorkflowRun
      ├── SavedEmailReply / ProviderWhatsAppTemplate
      └── BackgroundJob / Notification / SavedView
~~~

All cross-entity tenant relationships use composite keys where relevant. Source message, draft, attachment and workflow version must belong to the linked conversation/workflow, not merely the same tenant.

JSONB is appropriate for bounded workflow definitions/traces, provider settings/raw payloads, knowledge evidence snapshots, saved-view filters and user custom fields. Validate size/schema at boundaries and version application-owned documents. Tenant IDs, ownership, lifecycle, send outcome, retry schedule and policy versions that participate in constraints belong in structured fields.

Store counters such as message_count as maintained projections, never independent business truth. Define whether failed/queued/unknown outbound messages count, and provide a repair/recompute query. Separate immutable send intent and generation evidence from mutable delivery/review state even if both live in existing rows.

Indexes were inventoried, not benchmarked against production traffic. The 144 count includes PK/unique indexes and necessary tenant composites; it is not proof of overindexing. Retain correctness/uniqueness indexes. Measure actual EXPLAIN plans and pg_stat_user_indexes over a representative window before deleting query indexes; a zero scan count in the scratch DB is meaningless. Offset pagination in other modules is acceptable initially; inbox/message cursors are more urgent.

Existing production orphan/duplicate rows cannot be assessed without production access. Schema gaps show possible invalid states, not proof such rows exist.

## 6. Complexity and deletion report

| Candidate | Evidence/dependencies | Safe course |
|---|---|---|
| Two reply persistence paths and duplicated send-envelope/recipient rules | /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/replies.go, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/replies.go, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/automatic_replies.go | Replace with shared command/envelope/finalizer, then remove superseded SQL. Retain provider adapters and unknown-outcome handling. Highest-value consolidation. |
| Legacy escalation rule runtime vs workflow runtime | /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/escalation.go, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/workflows/runtime.go, escalation_rules and event rule_id | Migrate definitions, precedence, eligibility and historical references; parity test; stop old evaluator; drop only after no reads/writes. |
| Assistant retry row vs durable generation job | /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/assistant/repository.go, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/jobs/queue.go | Move claim/retry ownership once; keep decision evidence with draft/job result. Delete attempt table after backfill/reader migration. |
| Product-email outbox/providers/suppression/SNS transport | /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/transactionalemail/email.go, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/transactionalemail/email.go, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/transactionalemail/sns_webhook.go, worker, config, services/api, tests, AWS SDK dependencies | No production enqueue caller found. If deferred, remove all wiring/endpoints/env/tests and the three tables via safe forward migrations. AWS SDK direct deps can then be re-evaluated with go mod tidy/build. Not safe to delete just the tables. |
| Provider registries/capability interfaces | /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/integrations/email/registry.go, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/integrations/messaging/registry.go, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/integrations/catalog.go | Keep small real adapters. Reduce speculative exported capabilities that the product cannot execute. Do not flatten all channel behavior into handlers. |
| UI/backend workflow types and repeated status vocabularies | /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/apps/web/src/features/automations/api.ts, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/workflows/definition.go, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/contracts.go | One documented versioned contract + generated types or small checked fixtures; semantic boundary tests still required. Avoid a large schema framework. |
| Security audit vs domain histories | audit_events, workflow_runs, knowledge_events, lead_events | Distinct actors/retention/recovery purposes. Combine UI projection rather than indiscriminately merge storage. |
| Test fixtures | apps/web feature fixtures; test/support callers | No runtime fixture presentation was found through import search. Do not delete test data merely because filenames say fixtures. |
| Unused RequireActiveOrganization guard | /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/identity/service.go:259 | Integrate into command/worker authorization; deleting the unused function alone removes no actual protection. |
| Documentation/CI remnants from old migrations/auth | /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/README.md, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/docs/architecture/database-review.md, /Users/shriyansgandhi/Documents/Code/InquiryAIAgent/.github/workflows/ci.yml | Update to final tested behavior; maintain upgrade evidence. Historical migrations may need restoration, not deletion. |

No production package was proved safe for immediate isolated deletion. The biggest simplification is **fewer ways to change business state**, not fewer small Go files. The application compiles, so no Go import cycle is present; logical coupling through shared writable rows is the important cycle. API SQL is justified for read projections; stateful transaction policy should move out of handlers into shared commands.

## 7. PiG integration verdict

**Retain the bounded existing generator for this product stage. Do not add PiG’s coding session/runtime.** Revisit selected low-level components only when a concrete multistep, tool-using support task cannot be met by a simpler bounded loop.

Upstream was inspected at commit **e63c61c338e2aaf0d130513db2c2e63fe2e7dafd**, cloned read-only for analysis. PiG was not built, installed, executed, or integrated here.

| Question | Verified upstream evidence and implication |
|---|---|
| Can it embed? | Yes. Public [agent/agent.go](https://github.com/MichaelKinsy/PiG/blob/e63c61c338e2aaf0d130513db2c2e63fe2e7dafd/agent/agent.go) exposes NewAgent, AgentOptions, AgentTool and SendMessages/Continue. A separate process is not required. |
| What does it add? | Provider abstraction/streaming, multistep tool execution, event subscription, session/coding features, persistence hooks. Existing app already owns retrieval, workflow execution, draft persistence and actual delivery. |
| Can work be bounded/cancelled? | AgentOptions.MaxTurns exists; zero means unlimited, so explicitly set a finite limit. [agent/lifecycle.go](https://github.com/MichaelKinsy/PiG/blob/e63c61c338e2aaf0d130513db2c2e63fe2e7dafd/agent/lifecycle.go) exposes Subscribe, Abort, WaitForIdle. Application deadlines/budgets remain necessary. |
| Is coding harness safe by default for customer mail? | No. [coding/session.go](https://github.com/MichaelKinsy/PiG/blob/e63c61c338e2aaf0d130513db2c2e63fe2e7dafd/coding/session.go) defaults to read/write/bash/edit/grep/find/ls; Tools adds to that set. It provides NoTools, SkipBuiltinTools and AllowedTools controls, so the defaults can be disabled. Still prefer low-level agent with only explicit tools. |
| Persistence requirement? | Coding sessions default to JSONL session storage; caller-supplied SessionManager/NoSession controls exist. Low-level AgentOptions.OnMessagePersist permits application-owned persistence; there is no universal SQLite requirement. A durable SQLite package is an optional separate capability. |
| Security boundary? | [README](https://github.com/MichaelKinsy/PiG/blob/e63c61c338e2aaf0d130513db2c2e63fe2e7dafd/README.md) says it supplies no security sandbox and runs with user permissions. Tenant isolation must be enforced by our application and tool implementations. |
| Dependencies and compatibility? | [go.mod](https://github.com/MichaelKinsy/PiG/blob/e63c61c338e2aaf0d130513db2c2e63fe2e7dafd/go.mod) specifies Go 1.26 and toolchain 1.27.1; broad provider/coding/TUI/extensions dependencies include SQLite, wazero, esbuild and Bedrock-related packages. Not every dependency necessarily compiles into a low-level import. It is pre-stable 0.x; upgrade/API risk needs a pinned compatibility spike. |

If a future tool use case is justified, supply a bounded structured input: tenant-scoped source message, conversation revision, approved knowledge versions, policy version, rendered-template candidates, explicit unresolved fields and sent-message history. Expose only narrow tools such as lookup_this_customer_order or propose_handoff, deriving tenant/customer scope from execution context rather than model arguments. Tools produce proposals or read-only data; actual send remains an application command with policy/approval checks.

Persist execution checkpoints/results in PostgreSQL under the application job/draft identity. Resume only replay-safe steps; never rerun an external side effect because an agent transcript says it did not finish. Cap turns, time, tokens, tool calls and output size; cancel on takeover/newer source context. No shell/filesystem/general SQL/browser tool is required.

PiG could improve a future model/tool loop. It cannot replace the inbox, migration system, workflow transaction, authenticated channel connection, provider-event ledger or reliable send protocol. Adding it now increases the number of runtime/session abstractions without repairing the identified blockers.

## 8. Target architecture

Keep one Go modular monolith deployed as API plus worker, one PostgreSQL database, existing React frontend and channel adapters. Use a persistent shared blob volume initially if deployment permits. No Kafka, Redis, Temporal, generic graph engine or additional service is justified.

The companion [correctness blueprint](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/docs/audits/2026-10-15/correctness-blueprint.md) is the implementation contract. Its key boundary is:

~~~
HTTP / provider adapters / scheduler
                ↓
authorized application commands
                ↓
transaction: lock + validate revision + change state + evidence + durable job
                ↓
worker claims bounded work → provider I/O outside transaction
                ↓
command records outcome / durable event replay / read projections
~~~

Use existing messages as outbound intent/outbox, provider_events as inbound receipt/replay ledger, background_jobs for orchestration, drafts for proposals/approval evidence and workflow_runs for deterministic rule execution. Strengthen these structures before adding tables. A separate outbound_attempts table becomes justified only when one intent needs multiple distinguishable attempts/provider identities; do not invent it merely to rename existing rows.

### Lessons researched from competitors and primary design guidance

All sources below were fetched on 15 October 2026. These are official product docs/upstream source and primary platform guidance. Competitor behavior is evidence for product patterns, not proof of their private backend architecture. [Research source manifest](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/docs/audits/2026-10-15/research-sources.json).

| Source and observed behavior | Adopt here | Avoid copying |
|---|---|---|
| [Chatwoot conversation API](https://developers.chatwoot.com/api-reference/conversations/conversation-details) and [upstream model](https://github.com/chatwoot/chatwoot/blob/develop/app/models/conversation.rb): conversation owns contact/inbox/assignee, status and messages. | Treat conversation as the inquiry; add priority/ownership/lifecycle and a coherent timeline. | Another parallel ticket/inquiry/task hierarchy. Upstream develop link is mutable. |
| [Chatwoot automation](https://www.chatwoot.com/hc/user-guide/articles/1677689800-how-to-use-automation): event + conditions + actions. [Help Scout workflows](https://docs.helpscout.com/article/22-get-started-with-workflows): condition/action rules, manual or automatic. | Keep bounded rule lists, explicit triggers, all/any, ordered actions, versioned execution and simulation. | A generic visual programming language. |
| [Help Scout automatic workflows](https://docs.helpscout.com/article/1399-automatic-workflows): first matching execution prevents self-triggering loops; explicit order-of-operation documentation. [Front company rules](https://help.front.com/en/articles/2032): ordering/stop-processing semantics. | Define recurrence/idempotency scope per trigger/version/source; stable workflow order and explicit stop/override behavior. | Blindly applying Help Scout’s once-per-conversation policy to a product that must process each new inbound. |
| [Chatwoot WhatsApp templates](https://www.chatwoot.com/hc/user-guide/articles/1754940076-whatsapp-templates): externally approved templates sync into inbox; parameters are previewed and the 24-hour restriction is visible. | Import provider truth, show service-window state and template preview, refresh paused/rejected status. | Calling user-entered local metadata “approved.” |
| [Front accounts](https://help.front.com/en/articles/2060) and [account/contact rules](https://help.front.com/en/articles/2202): contacts belong to companies; contact/account fields drive assignment. | Canonical contact identity and optional company/custom-field-driven routing; link opportunities to contacts. | A full account-based CRM if small-business needs are satisfied by existing customer/company fields. |
| [Intercom Fin outcomes](https://www.intercom.com/help/en/articles/8205718-fin-ai-agent-outcomes): distinguishes resolutions, configured handoffs and other outcomes, including confirmed/assumed resolution semantics. | Measure human-approved/send-confirmed/handoff/confirmed resolution separately; show definitions. | Treating “model generated text” or “provider accepted” as resolved. Do not copy billing heuristics into inquiry correctness. |
| [AWS transactional outbox](https://docs.aws.amazon.com/prescriptive-guidance/latest/cloud-design-patterns/transactional-outbox.html): durable intent removes the DB/event dual-write gap; duplicate processing remains a concern. | Store state and pending work in one transaction; consume idempotently. Existing messages/jobs can fulfill this. | Claiming the pattern guarantees exactly-once provider delivery. |
| [PostgreSQL SELECT locking](https://www.postgresql.org/docs/17/sql-select.html): SKIP LOCKED is useful for multiple consumers of queue-like tables. | Keep PostgreSQL queue, leases, token-checked finalization, bounded workers and per-tenant fairness. | Using SKIP LOCKED as the whole business ordering protocol. |
| [Gmail sync](https://developers.google.com/workspace/gmail/api/guides/sync), [Graph notifications](https://learn.microsoft.com/en-us/graph/outlook-change-notifications-overview), [Graph delta](https://learn.microsoft.com/en-us/graph/delta-query-messages) | Provider APIs for native Gmail/Microsoft support: push hints plus durable incremental cursor/delta sync; full-sync recovery; subscription renewal. Keep generic IMAP fallback. | Assuming webhook arrival is a complete ordered message stream, or assuming IMAP app passwords meet all OAuth provider policies. |
| [Meta platform documentation](https://developers.facebook.com/documentation/business-messaging/whatsapp/about-the-platform) | Official Cloud API; provider IDs, signed callbacks, templates and capability-specific end-to-end validation. | Unsupported rich-media claims based only on adapter methods. |
| [Supabase securing Data API](https://supabase.com/docs/guides/api/securing-your-api) | Explicit scoped grants/exposed schemas; private backend data or RLS for exposed browser access; verify actual roles. | “No RLS therefore public” or “backend-only therefore grants do not matter.” |
| [OWASP prompt injection](https://genai.owasp.org/llmrisk/llm01-prompt-injection/) | Treat model input/output as untrusted; authorization outside prompts, bounded tools, deterministic approval gates, adversarial evals. | Prompts/confidence/question-mark checks as an authorization boundary. |

Native email strategy: IMAP/SMTP is a legitimate generic integration, not a fake provider. If launch scope explicitly promises Gmail/Microsoft first-class onboarding, OAuth and provider APIs are product work, not optional optimization. Gmail history expiry/invalid cursors require a full resync path; Graph subscriptions require renewal and delta state. Provider adapters own these details while the application owns normalized message identities, lifecycle, idempotency and delivery semantics.

### Minimal workflow contract

Retain the current inbound.v1 rule concept; evolve through a versioned schema. Initial triggers: inbound_message and explicit manual action; scheduled SLA checks stay dedicated jobs. Conditions: channel, text, contact fields, state/priority where justified. Actions: assign, set priority/status, create lead, propose draft, require human review, escalate. “Send” must request the same dispatch command and policy gate as every other sender.

No arbitrary code, unbounded loops, recursive triggers, shell tools or dynamic graph. Snapshot applicable versions at event processing; choose ordered execution and stop/override semantics. A workflow execution key is tenant/source event/workflow/version; historical published runs must remain reproducible. UI and backend share schema/validation fixtures, and simulation must state that external side effects are omitted.

## 9. Remediation plan

Engineering-day estimates assume an experienced Go/React engineer familiar with this code, existing provider accounts for testing, no unusual production data repair, and reuse of current modules. They include relevant tests and documentation, not platform app-review waiting time. They are ranges, not calendar promises. API/DB boundary work should precede UI polish.

| ID / priority | Work and affected files | Dependencies | Required proof | Days |
|---|---|---|---|---:|
| R01 / P0 | Shared send/review command, immutable envelope, canonical payload key, actor/edit snapshot; replies.go in HTTP/inbox, automatic_replies.go, assistant.go, messages/drafts constraints | Agree invariants and lock order | Two reviewers + auto/human race; reject-vs-send; crash after reserve/provider; stale revision; From/Reply-To/thread round trip | 5–8 |
| R02 / P0 | Durable callback replay and provider-aware delivery transitions; whatsapp.go, jobs/worker, provider_events/messages | R01 correlation contract | Status before send-finalize; duplicate/reordered read/sent; unmatched replay; authoritative reconciliation | 3–5 |
| R03 / P0 | Central conversation lifecycle commands/revision/priority; email.go, whatsapp.go, replies/finalizers, workflows, conversations handlers | R01 command boundary | Receive/reopen/wait/resolve/takeover transitions; newest inbound during send | 2–4 |
| R04 / P0 | Safe-auto eligibility/evidence versions; assistant repository/service, knowledge/policy model, sender claim | R01/R03 | Sensitive-field counterexamples, stale/expired facts, injected instructions, review fallback | 3–5 |
| R05 / P0 | Per-message workflow/generation barrier, claimed generation, deadlines/lease ownership, tenant fairness; jobs, workflows runtime, worker, assistant repository | R03/R04 snapshots | >50 rule-message backlog; two workers; lease expiry/restart; no duplicate model claim | 3–5 |
| R06 / P0 | Migration atomic ledger + verified fresh/legacy paths; migration runner, migration files, CI, runbook | Confirm deployed migration histories | Fault injection before commit; fresh bootstrap and legacy upgrade preserve rows; restore rehearsal | 2–5 |
| R07 / P0 | Tenant ownership constraints, scoped deployed grants/backend role, org-state guard, production egress/settings validation | R06 and data-quality checks | Cross-tenant direct SQL negative tests; actual anon/auth roles; private destination/DNS cases; suspended worker | 3–5 |
| R08 / P1 | Authenticated download, cache identity reset, UTF-8 history and failure visibility; MessageAttachments, API client, main/queryClient, assistant History | R01/R03 contracts | Real browser login/download/signout/user-switch; multiline/failed-history cases | 2–3 |
| R09 / P1 | Cursor inbox/thread pages, visible-tab polling, truthful counters/attention filters | R03 | >200 conversations, duplicate timestamps, incoming message while tab stationary, query plans | 3–5 |
| R10 / P1 | Timeline projection and agent decision metadata; conversation API/contracts, histories, inbox UI | R01–R05 | One thread explains draft→review→send→failure/callback/handoff with actor and versions | 3–5 |
| R11 / P1 | Real two-channel demo, minimal deployment/storage runbook, provider callbacks and restart validation | Required P0 slices/R08 | Customer email/WhatsApp arrives→draft→human edit→send→received; restart; correct tenant/origin/thread | 3–5 |
| R12 / P2 | Provider template import/status/components/preview; email allowlisted variables/rendering snapshots | R01, live provider access | Approved/paused/rejected locale/components; missing variables; rendered send snapshot | 3–5 |
| R13 / P2 | Merge legacy rules, add bounded status/priority/review/draft actions and precedence UI | R03/R05, explicit semantics | Simulation/live parity, legacy first-match equivalence, workflow/version FK, loop prevention | 4–7 |
| R14 / P2 | Lead-customer linking, SLA occurrence keys/no-recipient state, customer inquiry history | R03/R10 | Merge/edit identity updates; repeat escalation not suppressed; lead ownership and tenant tests | 2–4 |
| R15 / P3 | Production recovery/retention/security/load: backups + blob restore, alerts, queue operations, capacity/PII/secret rotation, deployment gates | P0/P1 plus actual hosting | Restore drill; provider outage; two-worker soak; failure dashboards; credential rotation; access review | 5–8 |
| R16 / P3 or P1 if promised | Native Gmail/Graph OAuth adapters, encrypted refresh, subscriptions/history/delta recovery and UI | Stable adapter/envelope contract; provider approvals | Token expiry/revocation, renewal, lost callbacks, invalid cursor, send/thread/attachments | 12–20 |
| R17 / optional | PiG low-level spike only after concrete tool requirement | Product evidence; all delivery logic stays outside agent | Pinned build/dependency evaluation, bounded tools, tenant/cancel/replay safety | 0 now; 2–3 if justified |

R01–R07 total **21–37 engineering days**. Through R11, a coherent pilot foundation is **32–55 days**. Through R15, including product completeness and production hardening, **46–79 days**. Native Gmail/Graph adds **12–20 days**, making **58–99 days** if both are required. These totals omit optional PiG and any large production-data repair; allow 20–30% planning contingency until legacy data/provider hosting are known. Necessary hardening should move earlier for the actual launch risk; “P3” does not make backup/restore optional at launch.

A constrained, supervised end-to-end demonstration is a smaller **8–14 day slice**, not full P0 completion: review-only assistant, one controlled worker/tenant, fixed send/review claim and email identity, reopen/wait transitions, download correction, configured real IMAP/SMTP + Meta accounts, verified incoming and received replies. Fresh scratch deployment only if legacy upgrade is irrelevant. Label unsupported media/native OAuth explicitly. Disable automatic send until R04/R05 and delivery recovery are proven. Demonstration success is not production readiness.

Refactor incrementally: introduce commands alongside existing read models; route one complete vertical path through them; migrate the remaining paths; remove bypass writers only when caller searches and tests prove they are gone. Preserve external API compatibility where feasible. Do not run old and new sending authorities concurrently, even as a “shadow” comparison.

## 10. Final engineering assessment

**What is already genuinely working?** Real Go services and React application build and pass existing tests. PostgreSQL persistence, basic tenant constraints, bounded workflow evaluation/publication, contact/lead storage, Supabase JWT verification, generic email and Cloud API adapter implementations are substantial. Local integration tests establish database/provider-simulation behavior; live delivery remains unverified.

**What is broken or misleading?** Shared draft approval/send exclusivity, callback replay/order, inquiry reopen/wait transitions, safe-auto content guarantees, per-message workflow ordering, attachment authorization and upgrade/CI assumptions. “Approved” WhatsApp templates and “never duplicate” claims exceed what local configuration/request idempotency establish.

**What is overengineered?** A parallel legacy escalation rule engine, product-email infrastructure without producers, speculative breadth in capabilities, and retry ownership split across assistants/jobs. The core transactional state model is under-specified despite this surrounding machinery.

**Are there too many database tables?** Not generally. Thirty-six is defensible for this scope. Remove two overlapping responsibilities after migration and optionally defer three product-email tables; preserve contacts/identities, conversations/messages/drafts, workflow versions/runs and delivery history.

**What is the single most important architectural correction?** One authorized transactional command layer must own conversation decisions and send intent, shared by HTTP, automation and workers. Constraints, revisions and jobs enforce its invariants; providers report external outcomes.

**What should we implement first?** R01: an exclusive human/automatic send-and-review protocol with an immutable envelope, full evidence and explicit unknown outcome. Then lifecycle and callback replay, before adding autonomous behavior.

**What should we stop building?** Stop adding agent runtimes, generic orchestration, graph editors, extra inquiry/ticket/task entities, broad capability promises and additional write paths until the existing message→decision→approval→send→outcome loop is coherent. Retain the working UI/adapters and build the refactor around the executable invariants in the companion blueprint.
