# Correctness by construction: the core redesign

15 October 2026. This is the design contract for the refactor. See the implementation report for which guarantees are implemented and verified versus still planned. “Correct by construction” is a precise engineering direction, not a claim that arbitrary code, networks or models can be made infallible.

## The central decision

Keep the existing product and adapters. Replace independent write paths with a small set of authorized commands. The command layer, PostgreSQL constraints, immutable facts, and explicit state machines must agree. HTTP handlers decode/authorize; workers claim/run; providers normalize I/O; frontend reads server truth. None independently invents a lifecycle transition.

Use current messages as send intents, drafts as proposals, provider_events as incoming event ledger and background_jobs as durable work. Do not start with a framework or event-sourced rewrite.

## Why the old core admitted these flaws

The system checked “is this draft available?” and then sent later. Availability is not ownership. It also keyed requests by browser-generated UUID rather than the business decision being approved. Automatic sending applied a different protocol. Both implementations could be locally reasonable while the combined system admitted duplicate sends.

Likewise, a callback handler assumed the outbound provider mapping already existed; a workflow caller assumed its batch implied all rules had run; a UI download assumed the authentication mechanism used by fetch also applied to browser links. These assumptions were not expressed as invariants or verified at the actual boundary.

The failure was not a missing use of sophisticated technology. The rules could be bypassed because several modules were allowed to construct or mutate business state directly. Correctness requires narrowing that authority and testing the allowed histories of the system.

## Invariants and their owners

| Invariant | Enforced by | Required regression proof |
|---|---|---|
| Every relation is within the authorized tenant and correct parent conversation/workflow. | Command context; composite FKs; backend role/query scoping | Cross-tenant and same-tenant wrong-parent inserts fail; HTTP access denied. |
| One provider inbound ID creates at most one stored inbound message. | Provider/account-scoped unique key plus ingest transaction | Duplicate/replayed batches, including partial batch failure. |
| A draft dispatch has at most one active/accepted/unknown send intent. | Locked conversation/draft command plus messages.source_draft_id partial unique index | Two humans with different request IDs; human vs auto; reject vs auto. |
| A request key cannot name two different payloads. | Canonical send-intent hash compared on replay | Same request ID + changed recipient/body/template/attachment returns conflict. |
| What was sent cannot change afterward. | Reserved immutable envelope, database update protection | Finalizer/retry cannot change recipients, body, RFC ID or source context. |
| A stale proposal cannot be approved as if it answered a newer inbound. | Latest-source/context validation at dispatch authorization | New inbound between render and approve returns stale/conflict. |
| Unknown provider outcome is not automatically retried. | Explicit state transition and retry policy | Crash/timeout after possible acceptance yields reconciliation, not a fresh send. |
| Delivery evidence never regresses from read to sent. | One provider-aware evidence merger, event ledger | All relevant event permutations, duplicates and delayed callbacks. |
| Every acknowledged webhook remains recoverable. | Durable raw event commit, replayable processing | Event arrives before mapping, process restarts, finalization later succeeds. |
| Generation cannot precede required workflow decisions. | Source-specific readiness barrier at claim/save/send | More rules than batch limit, missing/failed/running workflow, two workers. |
| Only the active generation lease can persist a result. | Claim token/expiry checked on save/failure | Expired worker cannot overwrite a successor’s result. |
| Sending/reply completion cannot hide a newer customer message. | Source-aware lifecycle transition under conversation lock | Inbound races send finalization; attention remains open. |
| Model output cannot authorize data access, payment, or external delivery. | Server-owned schemas, allowlists, approval and commands | Prompt injection, unknown tools/fields, unsafe clarification. |
| Auth identity change cannot reuse another identity’s cached business data. | Central cache teardown/scope change | Signout in another tab, 401, switch user, download after expiry. |
| Schema effects and migration evidence commit together. | Migration transaction + ledger insert | Ledger failure rolls back DDL. |

Not every invariant is currently fully enforced. The implementation report must list the remaining gaps; this table is the acceptance contract.

## A small command vocabulary

Proposed application API, not another public HTTP API:

~~~
ReceiveInbound(VerifiedProviderEvent, NormalizedMessage)
ClaimGeneration(TenantScope, SourceMessage, LeaseToken)
SaveProposal(Claim, ContextSnapshot, ProposedReply)
ApproveAndReserve(Actor, Draft, ExpectedContext, ImmutableEnvelope, RequestKey)
RejectProposal(Actor, Draft, ExpectedContext, Reason)
ReserveHumanReply(Actor, Conversation, ExpectedContext, ImmutableEnvelope, RequestKey)
ClaimAutomaticReply(Worker, Draft, CurrentPolicyEvidence)
RecordSubmissionOutcome(Intent, ProviderOutcome)
ApplyDeliveryEvent(VerifiedEvent)
TakeOver / Assign / Resolve / Reopen
~~~

In Go, make unsafe construction difficult: unexported command payload internals where useful; constructors validate; pass an authenticated tenant scope rather than arbitrary org strings from user bodies. Still validate scope at every public boundary: a struct type alone is not authorization. Use explicit result types for accepted, rejected, stale, in-flight, failed-before-acceptance and unknown. Do not encode a retry decision in an error string.

Read projections may join existing tables directly. Restrict state writes to their owning package/commands. A broad generic repository Update(map[string]any) defeats this design.

## Transaction boundaries

### Inbound receipt

1. Verify signature/authentication and bounded payload before trusting provider/account IDs.
2. Persist the event and dedupe identity. Resolve tenant/account from trusted configuration.
3. Lock the conversation; insert the new inbound only if not a duplicate.
4. Update customer identity, counters and inquiry lifecycle according to a documented transition.
5. Persist any required work in the same transaction.
6. Acknowledge only after durable commit. A provider notification can be a hint: native email adapters still use their cursor/delta to recover missing notifications.

Duplicated inbound messages must not reopen a conversation a second time or increment counts. Raw provider content is untrusted data, not instructions for SQL, HTML execution or model tools.

### Generate a proposal

1. Confirm this source’s applicable workflow phase has completed successfully or skipped according to its conditions.
2. Acquire a bounded generation lease with token and attempt count; only one current owner.
3. Snapshot message/context, published knowledge versions and policy. Release DB transaction before model I/O.
4. Generate within a deadline shorter than lease; bound history, input/output, attempts and provider cost.
5. Reacquire conversation lock. Validate lease, latest source, takeover, policy/evidence and readiness.
6. Persist proposal plus provenance atomically. Stale/expired result is discarded, not silently attached to a new source.

Persist model/version, prompt/config version, selected knowledge IDs/content hashes, safe decision codes, usage/latency and failure category. An explanation is an auditable reason/evidence record, not hidden model reasoning. Published knowledge needs immutable approval identity; edits require a new version or renewed approval.

### Approve and reserve one send

The irreversible boundary is authorization of dispatch, not the user opening a draft or the worker selecting it.

1. Lock conversation first, then draft, then policy/account/evidence as needed. All writers share lock order.
2. Validate active tenant/member/channel; draft source and current revision; review/takeover policy; WhatsApp window/template validity; attachment ownership.
3. Normalize one immutable envelope: channel/account, actual recipients, subject/body, template name/language/parameters, attachments, original source and actor. Allocate RFC Message-ID for email now.
4. Canonicalize/hash all user-relevant intent fields; compare any replay key against the stored intent. Do not hash an unstable regenerated timestamp or random ID as if the user changed content.
5. Insert outbound intent; atomically link/claim the draft and record review/edit evidence. A uniqueness constraint rejects competing claims even if a future caller forgets the code check.
6. Commit before network I/O. Do not keep row locks open during SMTP/HTTP calls.

A deliberate second follow-up reply is a new business intent. Replaying approval of the same draft is not a second follow-up. Definite pre-acceptance failure can permit explicit retry under a new attempt; an unknown outcome cannot.

### Submit and finalize

Call the provider with the persisted envelope and stable provider idempotency key where actually supported. A stable RFC Message-ID is useful evidence and threading identity; SMTP does not thereby guarantee deduplication.

Classify the outcome:

| Outcome | Meaning | Recovery |
|---|---|---|
| Rejected before possible acceptance | Provider definitively did not accept | Explicit retry allowed under policy; preserve attempt evidence. |
| Submitted/accepted | Provider accepted responsibility | Await callback/evidence; show submitted/accepted honestly. |
| Delivered/read | Provider supplies that level of evidence | Advance visibility and clear applicable uncertainty. |
| Unknown | Timeout/crash during/after possible acceptance | Preserve intent; reconcile; no blind resend. |
| Bounced/failed after prior acceptance | Delivery failed after submission | Show failure history; retry is a new deliberate action with customer/context checks. |

Finalization is idempotent and conditional on expected state. Updating zero rows must not increment counters or reapply lifecycle. Record external outcome even if a human changed assignment while the request was in flight.

Takeover or cancellation cannot revoke a network request already authorized/submitted. UI must make this boundary explicit: “sending” is not “still safely cancellable.” New inbound or takeover before authorization invalidates eligibility; after authorization, record it and keep new work open.

### Apply provider events

Persist first and process from the ledger. An unmatched provider ID is pending correlation, not a successfully applied event. Retry with backoff and operational visibility; never depend on the provider repeating an already acknowledged callback. Retention/quarantine is explicit and reversible.

Merge evidence using channel/provider semantics. Timestamp alone is insufficient when stronger positive evidence arrives late; rank alone is insufficient when failed/bounced is a separate branch. Preserve contradictory raw events, prefer authoritative evidence and flag unresolved conflicts. Only a winning evidence transition updates the current projection. Duplicate events can count as processed without changing that projection.

Finalization should schedule/retry pending events for its provider mapping, supplemented by periodic recovery. The provider ledger and send intent remain authoritative through process restarts.

## Inquiry lifecycle

Keep “inquiry” as the conversation. Distinguish lifecycle status from delivery status and from the temporary generation/send state.

| Event | Next inquiry state |
|---|---|
| First customer message | Open, unassigned or deterministically routed |
| New customer message while waiting/resolved | Open; clear resolved_at; old proposal becomes stale |
| New message while human handoff active | Needs attention / retain takeover, notify current owner |
| Human or permitted automatic answer submitted for latest source | Waiting customer |
| Reply submitted while newer inbound exists | Keep new inbound open/attention |
| Assistant cannot safely answer | Needs attention with explicit handoff reason |
| Review required | Pending approval only for current source |
| Human takes over | Needs attention + takeover; queued unsent automation cancelled |
| Human resolves | Resolved + actor/time/reason |
| Customer responds to archived thread | Defined reopen or linked new inquiry policy; never remain silently invisible |
| Definitive/unknown send failure | Visible attention/reconciliation; never mark customer answered just from a draft |

Priority is small structured data. Assignment is one owner or unassigned initially; team routing can be added when needed. Counters and attention lists are projections of this model, with repair tooling.

## Workflow and agent limits

Keep event → bounded conditions → ordered actions. Avoid loops and arbitrary code. Persist source/version/run keys and action traces. Define whether rules run once per source or once per conversation; existing product needs per inbound, so copy the principle of loop prevention from Help Scout, not its exact recurrence policy.

A single readiness function closes the current partial-batch flaw. Longer term, persist the applicable workflow version set as the source’s processing plan, rather than allowing rule edits to retroactively redefine in-flight work. Failed rules must yield a visible blocked/handoff state, not silent starvation.

The agent should propose, not transact. Start review-only. Allow unattended fixed clarification fields and exact approved answer units only after evaluation and send-time evidence validation. No shell, filesystem, generic SQL, arbitrary HTTP or unrestricted cross-customer lookup tool. If tools become necessary, build tenant-bound read/propose tools whose scope comes from application context. PiG’s low-level loop can be evaluated then; its coding harness is inappropriate for inbox processing.

## Evolution without a destructive rewrite

1. Record pre-refactor audit and current behavior.
2. Add constraints/claims/snapshots through forward migrations; do not rewrite applied baseline checksums.
3. Introduce command paths; redirect both human and auto send. Stop bypass writers.
4. Repair provider-event recovery and inquiry transitions.
5. Fence generation and enforce workflow readiness at multiple state boundaries.
6. Unify operational timeline and user feedback; repair auth/download/cache contracts.
7. Prove real provider paths in a disposable pilot environment.
8. Migrate legacy escalation rules only with equivalence tests and retained history.
9. Consolidate retry state once there is one owner; remove unused transport/product scope deliberately.

Migrate one vertical flow at a time and verify compatibility. Shadow read/decision comparison is useful; shadow external sending is unsafe. Existing legacy databases need a separately tested upgrade/adoption path before deployment of the replacement baseline.

## Prevent recurrence in engineering practice

- Every state-changing PR names the invariant it adds or changes, all competing writers, its linearization point and its failure/retry policy.
- Keep a small transition matrix in code/tests. New status or action requires updating every transition/projection/constraint contract.
- Search for direct writes to owned state; enforce package boundaries in review or a lightweight repository check. Not every literal SQL string is a policy violation—read projections are fine.
- Test state histories and interleavings: property/model tests, SQL constraints, concurrent real-DB workers, provider fault injection, restart scenarios. Happy-path snapshots alone cannot prove exclusivity.
- Test migrations from both an empty database and representative deployed versions, with data preserved. Include a ledger-failure test.
- Add representative browser tests at cross-cutting boundaries: real bearer download, signout/user switch, stationary inbox, stale approval. Component mocks alone miss transport behavior.
- Gate capabilities by actual end-to-end implementation, not an adapter’s method list.
- Monitor invariant breaches and recovery backlog: old queued/unknown sends, unmatched events, expired leases, blocked workflows, stale drafts, missing recipients. Alerts identify action, tenant and correlation ID without dumping message content/secrets.
- Measure quality with a versioned representative inquiry set and human outcomes; keep sensitive-field/injection counterexamples permanently.
- Deploy incrementally with safe rollback of code and forward-compatible schema; perform a restore drill before customer data is entrusted to the system.

The objective is that an ordinary future implementation mistake encounters a type/command/constraint/test barrier before it can become an external side effect. External delivery and probabilistic generation still require bounded uncertainty and honest product states.
