# Implementation and verification after the principal-engineer audit

15 October 2026. The audit and remediation plan preceded the authorized code changes. Three Luna subagents implemented independent send-authority, delivery/lifecycle and frontend corrections; the primary agent reviewed their boundaries and added assistant, migration, schema and configuration corrections. Existing user modifications were preserved. No production database, external customer message, commit or deployment was involved.

## Outcome and scope

The highest-risk coordination paths now have substantially stronger transactional and database boundaries. This is a focused correctness refactor of the existing modular Go application and React/Vite frontend. It is not a completed replacement of the product or a proof that every operation is correct. The website channel now exposes public session/message APIs for a customer-owned UI, connected to the shared inbox, workflows, assistant and reply coordinator. No hosted widget is included. See the [integration guide](../../website-api.md).

The [audit snapshot](principal-engineer-audit.md) describes pre-change findings. The [blueprint](correctness-blueprint.md) describes the target and remaining work. The [product analysis](product-viability.md) and [respond.io research](respondio-deep-dive.md) explain why feature parity alone is not a switching proposition.

## Changes implemented

| Boundary | Result | Main implementation |
|---|---|---|
| Send authority | Human and automatic paths share conversation/draft locking, transactional reservation and finalization; manual replies cancel conflicting queued automation; in-flight/uncertain sends block conflicting dispatch. | `internal/inbox/replies.go`, `send_intent.go`, `automatic_replies.go`; HTTP replies/review handlers. |
| Intent and retries | Persist full recipient/thread/template metadata, request hash and draft/source links before provider I/O. Replaying a request key with a changed payload conflicts. Email uses a stable persisted RFC Message-ID. | `internal/inbox/send_intent.go`; email adapter; migration 0004. |
| Database enforcement | Immutable reserved message envelope, one active reservation per draft, generation lease shape, same-tenant/source/parent-context FKs. Additional same-org conversation and workflow-owner constraints prevent links to the wrong parent inside a tenant. | Additive migrations 0004 and 0005. |
| Generation ownership | Claim tokens and expiring leases fence concurrent/expired generators; bounded attempts and a model deadline prevent unlimited work. Save rechecks context/policy under locks. | `internal/assistant/service.go`, `repository.go`, `domain.go`. |
| Per-message workflow ordering | Generation and automatic dispatch require every applicable active workflow to have a completed/skipped live run for that inbound. Failed/missing/running work blocks. | `public.inbound_workflows_ready`; assistant repository and automatic sender. |
| Automatic eligibility | Fixed server-allowlisted safe clarification questions; unattended fact answers require a complete normalized approved fact, not a substring. Policy snapshot and current knowledge are revalidated at reservation. Sensitive/arbitrary questions and unsupported paraphrases stay in review. | Assistant eligibility and sender. |
| History/freshness | Complete current inbound plus relevant earlier turns within one configured request budget; bounded recent/full-text candidate retrieval; explicit omissions force human review. Preserve multiline UTF-8, exclude failed/queued/uncertain outbound and use local inbound receipt ordering for freshness. | Assistant repository, service and model client. |
| Public website channel | Origin-bound 24-hour opaque sessions with hash-only storage; isolated anonymous contacts; session-scoped idempotency; visitor-only paged messages; revocation and current account/origin checks. | Website service, public HTTP routes, additive migration 0006. |
| Local publication | Website human/automatic replies reserve and finalize atomically through the shared coordinator; submitted means locally available and intentional supplemental human replies are allowed. | Reply coordinator and automatic sender. |
| Website administration | Channel setup, assistant modes, text composer, filters/saved views and workflow channel selectors. Older clients preserve omitted website policy fields in the UPSERT. | Admin HTTP and React application. |
| Provider delivery | Persist and replay unmatched signed WhatsApp status events with locking/backoff; preserve stronger delivered/read evidence against delayed weaker events. | `internal/inbox/delivery.go`, `whatsapp.go`; Cloud API decoder. |
| Inquiry attention | Genuine new inbound reopens waiting/resolved/archived inquiries; duplicate inbound does not. Completed replies move open inquiries to waiting-customer only if their source is still current. Newer unread inbound remains visible. | `internal/inbox/lifecycle.go`, ingestion, reply finalization. |
| Worker ownership | Renew queue leases; cancel work after ownership loss; bounded job lifetime; schedule durable unmatched-status replay. | `workers/worker/main.go`. |
| Migration atomicity | Apply DDL and record its migration ledger row in the same transaction; CI checks forward-only migration idempotency. | `internal/platform/migrate/migrate.go`, atomic regression tests, CI. |
| Frontend data | Authenticated attachment blob downloads with visible errors; revoke object URLs; clear caches on signout/user change/401; refresh visible inbox/attention views every 30 seconds. | Attachment UI, session cache and polling helpers. |
| Tenant/configuration | Self-service workspace creation activates only after verified owner membership in the transaction; processing/send guards require active tenant; production WhatsApp settings reject unknown keys and pin the official Graph endpoint. | Identity repository, workflow runtime, HTTP WhatsApp settings. |

The send path now treats provider-accepted, delivered and uncertain as different evidence. Generic SMTP cannot promise recipient delivery or exactly-once transport. An unknown result needs reconciliation rather than automatic resend. Constraints and locked state transitions improve guarantees inside this application; they do not grant an external provider a transaction spanning our database.

## Verification

Final check results are recorded below after completion. Earlier baseline results are retained separately in the audit snapshot. The local databases are `postgres:///inquiry_audit_20261015_test` (baseline-to-additive upgrade and targeted regressions) and `postgres:///inquiry_refactor_20261015_test` (fresh chain applied during final verification). These are isolated, disposable local databases; no hosted project was inspected. The website phase additionally verifies the complete six-migration chain on a new disposable database, `inquiry_website_20261015_test`.

| Command/check | Observed result |
|---|---|
| `go test -count=1 ./...` | Passed after the core changes; final race-enabled run below also executes Go unit tests. |
| `go test -race -count=1 ./...` | Passed after final product-code edits. This checks Go memory races, not every database/provider interleaving. |
| `go vet ./...` | Passed after final product-code edits. |
| `INTEGRATION=1 TEST_DATABASE_URL=postgres:///inquiry_audit_20261015_test go test -count=1 -tags=integration ./internal/assistant` | Passed, including generation-claim, local-receipt freshness and already-covered-source regressions. |
| Final full integration suite on `inquiry_refactor_20261015_test` | **Passed**: `INTEGRATION=1 TEST_DATABASE_URL=postgres:///inquiry_refactor_20261015_test go test -count=1 -tags=integration ./...`. The earlier phase passed with migrations 0001–0005. Website-phase results for all six migrations are recorded below. |
| `apps/web: npm run check` | Passed TypeScript, ESLint and **52 test files / 290 tests**. |
| `apps/web: npm run build` | Passed production Vite build. |
| Fresh local schema catalog | After migration 0006: 38 application tables plus migration ledger; 107 FKs; 158 indexes. The two new tables are website sessions and their request ledger. The schema appendix remains a labeled audit baseline, not this updated catalog. |
| `git diff --check` and artifact references | Passed whitespace check; 467 local Markdown references checked for existing files and valid line bounds before final link regeneration. |

The initial post-refactor integration attempt failed on a real nil/NULL empty-array insert in the shared send path, legacy automatic fixtures without a policy snapshot, and scenario tests assuming a globally empty assistant queue. These were corrected. The new direct-database test also needed valid hash/status fixture values before it could reach the intended FK/immutability assertions. These failed attempts are not counted as passing checks. Fresh chain application and subsequent idempotent fixture initialization succeeded; a legacy pre-baseline upgrade was not tested or implemented.

Meaningful regressions cover concurrent generation claims, stale lease owners, per-source workflow barriers, sensitive clarification rejection, full-fact grounding, unchanged reserved RFC identity, database envelope mutation, cross-parent links, provider callback ordering/replay and browser cache/download behavior. The final report must distinguish these simulated-provider/database checks from live-service verification.

Final website-phase checks:

| Check | Observed result |
|---|---|
| Full fresh integration suite | Passed: `INTEGRATION=1 TEST_DATABASE_URL=postgres:///inquiry_website_20261015_test go test -count=1 -tags=integration ./...`; migrations 0001–0006 applied together. |
| Go unit/race suite | Passed: `go test -race -count=1 ./...`. |
| Go static analysis | Passed: `go vet ./...`. |
| Frontend validation | Passed: `npm run check`, 52 files / 290 tests; production build passed. |
| Website HTTP flow | Passed including final empty-object/null request validation. |
| Documentation/whitespace | `git diff --check` passed; 254 local Markdown references checked after regenerating source links. |

## Website and model-context follow-through

The eight-message cutoff was a resource guard, not a meaningful inquiry boundary. It could discard qualification facts merely because more messages arrived. The new selector uses `LLM_MAX_INPUT_TOKENS` (default 8000) for policy, serialized metadata, approved knowledge and history together. Its conservative accounting charges one token per UTF-8 byte plus framing; it intentionally underuses models' actual token capacity rather than depending on an unverified tokenizer. Oversized required current context fails explicitly without clipping. Earlier candidates are capped at 64 recent plus 64 full-text matches, skip bodies over 16 KiB, and report all retrieval/budget omissions. Full-text scoring/counting still scans eligible history; this bounds application memory and model input, not database work independently of conversation size. Durable memory and tokenizer-specific optimization remain future work.

The visitor API end-to-end regression covers allowed/disallowed CORS, missing token, separate visitors/channels, rejected tenant selectors, invalid/oversized messages, idempotency and changed-content conflicts, actual assistant draft generation, draft privacy, staff approval/publication/replay, keyset pagination, removed origin, disabled channel and session revocation. Domain regressions cover expiry, token hashes, lifecycle reopening, supplemental manual publication and atomic automatic publication. Workflow tests ensure a website-only rule excludes email and WhatsApp.

The first website DB run exposed an untyped JSONB parameter; it was fixed with an explicit text cast. A new long-history test also initially omitted the required `sent_at` fixture field; the fixture was corrected before final verification. Neither failed attempt counts as a passing check. Public APIs require migration 0006 and a correctly configured edge/proxy. Per-process rate limits and a transactionally enforced active-session quota do not establish production abuse resistance or load capacity.

## Why the flaws happened and how to prevent recurrence

The recurring cause was multiple locally plausible implementations of one business operation. HTTP approval, automatic sending, ingestion, workflow processing and provider callbacks each owned part of the state transition. Checks performed before provider I/O did not reserve authority across competing workers; global batch order substituted for a per-message prerequisite; status fields represented different evidence without a shared transition rule. Success-path tests did not exercise enough event interleavings or direct database bypasses.

The prevention rules are concrete:

1. A state-changing command has one application owner. All entry points call it; adapters translate I/O and do not grant business permission.
2. Define invariant, lock order, linearization point, permitted transitions and recovery behavior before implementing the command. Keep provider I/O outside database locks, after an immutable reservation commits.
3. Encode parent/tenant identity, uniqueness and immutable facts in the database where possible. Use runtime checks for current policy, provider restrictions and permissions that cannot be represented as static FKs.
4. Every external side effect needs a persisted intent, stable request identity, explicit uncertain outcome and a recovery path. A retry must replay authority, not manufacture a fresh permission.
5. Test adversarial event order: two workers; manual versus auto; new inbound during send; policy/knowledge changes; response before finalization; duplicate/late callbacks; crash between reserve and provider/finalize. Test direct SQL attempts to violate critical invariants.
6. Couple schema and application changes to migration evidence. Existing histories are supported explicitly; a successful clean install does not establish upgrade safety.
7. Treat the operator's attention queue and explanation as part of correctness. Show waiting-on-us, uncertain delivery, failed workflow, overdue ownership and the next recovery action.
8. Turn production incidents into a regression at the owning boundary and observable recovery, rather than duplicating a guard in another handler.

These rules require ongoing code review and verification; “correct by construction” should name specific enforced properties, not serve as a blanket reliability claim.

## Remaining release blockers and limitations

- **Legacy migration compatibility remains unresolved.** The working tree already replaced the old 0001–0041 chain with a new baseline. No verified in-place upgrade exists for an installation using that legacy history. Do not deploy this chain to such a database or rewrite its ledger; build and test a non-destructive compatibility plan first.
- **Live integrations and hosted security are unverified.** No real mailbox, Meta account, delivery callback chain, hosted Supabase configuration, live model evaluation or browser end-to-end session was exercised. Test fixtures establish bounded behavior, not production readiness.
- **Generic IMAP/SMTP outbound networking is not comprehensively protected against private-network/SSRF use.** Pinning new WhatsApp settings does not solve generic mail egress or audit previously stored overrides. Deployment needs an explicit permitted destination/network policy and credentials/onboarding review.
- **Not every relationship or business transition is centralized.** Existing subordinate FK gaps, assignment/escalation/lead consistency and the full operator timeline still need the staged blueprint work. No blanket tenant-isolation proof is claimed.
- **Local timestamp ordering is not a durable per-conversation sequence.** Moving freshness away from provider sent time prevents a customer Date header from dominating. Simultaneous timestamps/transactions still warrant a monotonic receipt revision if strict total arrival order is a requirement.
- **Transport recovery is incomplete.** A provider can accept after local uncertainty; evidence correlation and operator recovery must be proved on the real provider. No exactly-once external email guarantee is possible from a stable Message-ID alone. Late finalization after reconciliation, suppression/bounces and exceptional retries need live drills and explicit policy.
- **Product completeness remains substantial.** A hosted widget is outside the requested website API scope. Verified cross-channel identity/handover, durable qualification/commitment memory, follow-up scheduler UI, complete exports, onboarding, general history/export completeness, provider template approval/media parity, mobile runtime and revenue attribution remain incomplete.
- **Pilot economics and demand are unproven.** Respond.io and other competitors already sell the broad feature set and revenue proposition. A paid pilot must establish a repeated unmet job, switching feasibility and manageable support cost.

Proceed to a controlled supervised pilot only after the applicable blockers are addressed for its deployment. This report does not authorize or announce a public production launch.
