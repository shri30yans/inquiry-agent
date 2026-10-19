# Product design: website-first conversations with trustworthy AI and handoff

Derived from [customer evidence](../research/customer-evidence.md) and the product goal. The evidence sample came largely from WhatsApp-focused forums, so it over-represents WhatsApp; it is used for channel-independent requirements only. Decision (user, 2026-10-16): website chat is the primary channel. A good website flow reduces the need for WhatsApp. WhatsApp and email are supported channels, not the wedge.

## Positioning

Not a generic Crisp/respond.io clone. Inquiry helps a small team turn visitors on its website into answered questions and qualified, followed-up leads: a widget that answers from approved knowledge, asks for missing details, and hands off to a person with full context. AI never fights a human, nothing is lost silently, and the bill is predictable. Email and WhatsApp feed the same inbox.

## Design requirements traced to evidence

| Evidence | Requirement | Owner module |
| --- | --- | --- |
| Bot re-enters after a human replies | Any human outbound on any channel sets takeover and stops AI; resume is an explicit action or an idle timeout. WhatsApp echo events from the Business app are one adapter detail, handled after the website flow. | `handling`; channel adapters |
| Customers repeat themselves after handoff | Handoff carries a short summary, collected fields and actions taken, shown at the top of the thread | `runtime`, `conversations` |
| Lead leakage, manual qualification at high volume | Qualification flow: ask for missing fields, store them as typed contact fields, assign owner, show a follow-up queue with due times until a disposition | `leads`, `contacts` (typed fields), `handling` |
| Delayed or missing inbound messages | Per-channel health: last inbound time, webhook failures, unprocessed backlog, a visible alert. Idempotent ingestion plus reconciliation. | `delivery`, `analytics` |
| Cleared history broke automation | State lives in our database (contact fields, lifecycle, conversation facts), never only in the chat transcript or the prompt | `contacts`, `conversations` |
| AI cost higher than humans; unpredictable bills | Retrieval returns at most a few short chunks; per-workspace monthly AI budget with hard stop and handoff; usage ledger and cost estimate in the UI | `knowledge`, `runtime`, `analytics` |
| Manual knowledge-gap tracking, weak learning from escalations | Log every question the agent could not answer; one-click "add answer" from an escalated thread | `knowledge`, `agents` |
| Stale policy answers | Knowledge entries have review dates and expire into "needs review" | `knowledge` |
| Account disabled, API risk | WhatsApp, when enabled, uses the official Cloud API only; show quality warnings; no unofficial connectors | WhatsApp adapter |
| Setup needs a developer | Guided setup: paste one snippet, pick a lead-qualification template, test in the widget preview, publish | frontend, `agents`, `website` |
| HubSpot sync requested | Structured export and a webhook now; a native HubSpot adapter only when a paying pilot asks | `integrations` |

## Primary flow to perfect first

Visitor opens the website widget (anonymous) -> optional name and email -> AI answers from approved knowledge with citations, or asks for missing details -> unsafe or unanswered questions hand off to a teammate with a summary -> teammate replies in the inbox -> visitor resumes later via the stored token or the site's signed identity. Email and WhatsApp reuse the same conversation, handling and delivery code.

## Deprioritized until pilots demand them

WhatsApp-specific features (echo takeover, template workflows, coexistence), Instagram/Messenger channels, campaigns and broadcasts, voice, a visual workflow canvas, advanced analytics, a full CRM. Existing message rules cover simple internal automation.

## Acceptance scenarios (the seven in the evidence, run as integration tests)

1. Visitor asks a multi-part quote request with missing data: agent asks for the missing fields and stores them.
2. Angry or late-delivery message: immediate handoff with summary, no cheerful bot reply.
3. Duplicate webhook event: one message, one reply.
4. CRM/export write fails: recorded as failed, retried within bounds, never reported as done.
5. Human takeover after a long conversation: bot stays silent until resumed.
6. Teammate replies from the inbox while the bot is active: bot pauses (WhatsApp phone echo later).
7. Reconnect after history cleared: state and follow-ups intact.

Run the same scenarios against Crisp and respond.io before claiming any advantage.

## Success measures for a pilot

First response time, qualified leads, follow-up completion, operator minutes per lead, error and retry rate, takeover correctness, and total monthly cost.

## Contact capture: ask only when there is a reason (user decision 2026-10-17)

Name and email are never required to start a chat. No pre-chat form by default. Patterns borrowed from public docs (summaries only, unverified in depth): Intercom keeps an email field skippable; Chatwoot makes each pre-chat field required or optional; Crisp and respond.io skip the form when the site passes the visitor's identity.

Rules:
1. **Known identity skips everything.** A signed host-site token means no question is asked.
2. **Anonymous by default.** The visitor chats, gets AI answers and can resume with the stored token without giving any detail.
3. **Ask just in time, once, and skippable.** The system asks for a contact only when a concrete need exists:
   - *Reachability:* a handoff is requested or an answer needs a human and no organization member is explicitly available with a heartbeat from the last two minutes. Card: "We will get back to you. Where should we reach you?" (email; phone optional).
   - *Qualification:* the agent's playbook needs a specific field (for example a quote needs an email). The agent asks for only that field, in the conversation, and stores it as a typed contact field.
   - *Optional offer:* a quiet "Email me this conversation" control is always available and is never forced.
4. **Never re-ask.** A skipped or answered request is remembered for that visitor token and conversation.
5. **Admin control stays minimal.** Website channel setting `contact_capture`: `when_needed` (default) or `before_chat` (an admin-defined optional form with per-field required flags, for businesses that insist). No third mode.

Design (decoupled):
- `handling` decides *when* a request is needed (a rule over handoff state and playbook needs). It emits a typed system message kind `contact_request` with the list of wanted fields.
- `conversations` stores that message like any other system message; no special table.
- `website` renders it in the widget as an inline card and exposes one endpoint to answer or skip. The answer is validated and linked to the contact through the `contacts` public API with provenance `self-reported`. A signed host identity is the only `verified` source.
- `contacts` stores values as typed fields and handles merge by identity, never by name.
- Offline path: with an email on file, a teammate reply is also emailed to the visitor, and the thread continues on the same token or via the email channel.

Acceptance: a visitor can complete a full chat with no personal data; a handoff with no one online produces exactly one skippable request; a skipped request is not shown again; a signed identity produces zero requests; an invalid email is rejected with a field-level message and nothing is stored.

Teammate presence is set in the app sidebar as Available or Away. The visible signed-in tab refreshes its heartbeat every 60 seconds; presence becomes unavailable after two minutes without a heartbeat. Team settings show each member's effective availability.
