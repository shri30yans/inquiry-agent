# Message flow

## Inbound to a reply

```mermaid
flowchart TD
  Source[Email poll, WhatsApp webhook, website visitor] --> Ingest[Normalize and persist inbound]
  Ingest --> Contact[Resolve or link contact]
  Contact --> Resolve[handling.Resolve]
  Resolve -->|takeover| Human[Human inbox]
  Resolve -->|routing_rule| Rule[Assign and escalate]
  Resolve -->|known_answer| Fixed[Approved fixed answer]
  Resolve -->|agent| Agent[Published Agent runtime]
  Resolve -->|human| Human
  Agent --> Gate[Reply policy and evidence gate]
  Fixed --> Gate
  Gate -->|eligible auto| Reserve[Reserve delivery]
  Gate -->|review| Draft[Save draft]
  Reserve --> Send[Channel sender]
  Send --> State[Persist result and reconcile if uncertain]
```

### Ingestion and identity

Email is polled by `channelsync.EmailSyncer`; WhatsApp events are verified and ingested by the API webhook; website requests are origin- and visitor-token-scoped by `website`. All use `conversations` ingestion to persist a normalized message and conversation. Provider event IDs, message/thread keys, or website `(visitor_id, client_request_id)` records make retries idempotent. The contacts service resolves channel identity and links the conversation to a contact where available. Website visitor conversations begin anonymous; verified host claims or captured fields can link contact information later.

### Exactly one handling decision

`handling.PostgresResolver.Resolve` evaluates one inbound message in this order:

1. `takeover`, when the conversation has `human_takeover=true` or a later `teammate_replied` activity event exists.
2. The highest-priority enabled policy escalation rule that matches the message (`routing_rule`).
3. A normalized exact known-answer phrase (`known_answer`).
4. The policy's active Agent version when response mode is not `human` (`agent`).
5. Otherwise `human`.

The result is one path. Manual escalation and `needs_attention` set takeover. A human teammate reply creates a `teammate_replied` event attributed to a user; the database function `inbound_requires_takeover` makes that event suppress agent/known-answer work for inbound messages received before that reply. Explicit human takeover also suppresses automated work. Resolution/reopen behavior is represented by conversation state and activity events.

Contact capture during a website handoff uses `presence.AnyAvailable(org)`, not conversation assignment. Presence is true when any active organization member explicitly set `available` and sent a heartbeat within the fixed two-minute window. The signed-in app shell sends heartbeats every 60 seconds while its tab is visible; a stale heartbeat makes that member unavailable until the next heartbeat.

### Agent loop and evidence gate

The worker's `agents.Service` claims eligible inbound work, checks it is still current, loads the immutable Agent snapshot, knowledge and conversation history, then calls `runtime.Loop`. The loop permits only registered tools listed by the published Agent, validates JSON arguments, authorizes each call, and records requested/executed/confirmed/unknown/failed evidence. Tool calls and model calls have bounded time; generation claims are cancelled when candidate authority goes stale. Model confidence does not itself authorize sending.

The generated proposal is saved as a draft. Automatic delivery is queued only when the deterministic reply-policy checks accept the proposal and its evidence; knowledge-based answers must retain current approved evidence. Unsafe, refused, incomplete, stale, or uncertain work remains for review or handoff. Fixed known-answer replies pass through the shared sender and channel-safety checks too.

### Delivery states and reconciliation

Outbound messages have database-constrained delivery states: `queued`, `submitted`, `accepted_by_provider`, `delivered`, `read`, `bounced`, `failed`, or `unknown`. A reply reservation writes the intent and published outbound message before the provider call, keyed by the client request and send-intent hash. One active intent per draft is enforced. Retries with the same request are replayed; changed content conflicts. An interrupted/uncertain send is marked `unknown` and is not blindly resent. Staff reconciliation records a resolution from `unknown` to `delivered` or `failed`; WhatsApp status webhooks update provider receipt state with timestamp ordering. Website publication is local: `submitted` means available to visitor polling, not read by a visitor.

### Outbound webhooks

Account-owned outbound webhook configuration stores one endpoint and encrypted signing secret. Source domains append durable event deliveries in their transaction. The worker claims due deliveries, signs and posts them with a five-second timeout, records `requested → executed → confirmed` or `failed`, and retries failures with bounded attempts/backoff. Delivery replay is available for exhausted failures. This webhook facility is distinct from channel reply delivery.
