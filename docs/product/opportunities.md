# Integration and feature opportunities

Reviewed on 2026-10-14. This is a product recommendation, not a commitment to ship
every item. Public-site cards distinguish available integrations from planned
directions. No new channel adapter is implemented by the showcase changes.

## What we can offer today

Inquiry can offer small sales and service teams a shared email/WhatsApp inbox,
contact history, knowledge-grounded AI drafts, team assignment, attention queues
and SLA alerts, a lead pipeline, reusable replies, tested automations and outcome
analytics. Teams can review every suggestion and opt in to narrowly bounded automatic replies.

Lead with the business outcome: **every enquiry has an owner, a useful answer and
a visible next step**. The strongest initial package is for property agencies and
consultancies: connect existing channels, load services/FAQs, route qualified
enquiries and create a lead from the conversation. No separate vertical tables
are needed; use recipes, knowledge and existing custom fields.

| Integration | Current support | Opportunity |
| --- | --- | --- |
| Email | IMAP/SMTP inbox/outbox connections. Compatible Gmail/Outlook accounts require standard mail access. | Native Gmail/Microsoft OAuth and push updates for easier connection and lower latency. |
| WhatsApp | Official Meta Cloud API, inbound webhooks, replies and manually entered approved templates. | Template sync, send-time 24-hour-window checks, inbound media and starting conversations from a contact. |
| Websites | No chat widget or public form-ingestion endpoint. | Embeddable widget and enquiry forms for WordPress, Shopify and custom sites. |
| Instagram / Messenger / SMS | No adapters. | Add official provider adapters after core channels are reliable; share contacts/inbox rather than creating separate products. |
| CRM / commerce | No external CRM or order connectors. | HubSpot/Zoho lead sync, Shopify/WooCommerce order lookup and conversation context. |
| Calendar / payments | No booking/payment connectors. | Google/Microsoft calendar availability, appointment confirmation and provider-hosted payment links. |
| API / Zapier / Make | Authenticated app API exists; no supported public developer API or outbound event subscription product. | Scoped API keys, signed events, retries and a documented connector surface. |

## What to build first

| Priority | Feature | Customer value | Small first release |
| --- | --- | --- | --- |
| 1 | Follow-ups and “waiting on customer” | Enquiries stop disappearing after the first reply. | Due date, owner, snooze and a due queue on existing conversations/leads; durable jobs create in-app reminders. |
| 1 | Website enquiries | Capture enquiries before visitors leave; turn anonymous traffic into an owned conversation. | Embed a form, collect consent/contact details, ingest to the shared inbox and optionally create a lead. Add live chat after this path is proven. |
| 1 | Easier channel setup | Connect a business without server/password troubleshooting. | Native mailbox OAuth; guided Meta connection; real health and reconnect prompts. |
| 1 | WhatsApp completeness | Fewer failed replies and less manual setup. | Sync approved templates, check the service window before send and show a template alternative; support inbound media. |
| 2 | Lead qualification and booking | Convert a question into a booked viewing or consultation. | Structured qualification suggestions, a booking-link reply and a confirmed booking outcome. Start with human approval. |
| 2 | Summaries and handoff | A teammate can pick up a thread without rereading every message. | On-demand summary showing the request, known facts, open questions and next action; link back to source messages. |
| 2 | Order/status lookup | Give specific answers instead of generic drafts. | One read-only commerce connector that looks up an order after contact verification. |
| 2 | CRM sync and exports | Avoid re-entering leads into the owner's existing tools. | CSV export first; then one CRM connector with stable external IDs, deduplication and visible sync failures. |
| 2 | Daily digest and outcome reporting | Show the owner which customers and leads still need action. | Due follow-ups, breached SLAs, stale leads and verified bookings/wins. Product email uses the existing outbox, not customer mailboxes. |
| 3 | Selective automatic replies | Handle repetitive, low-risk questions quickly. | A narrow safe-auto mode already sends only deterministic eligible answers and handoffs. Next, add per-category opt-in, clearer evidence display and an operator review history before widening coverage. |
| 3 | Multilingual assistance | Serve customers in their preferred language. | Detect language and suggest translated drafts; review quality on real business terminology before promising language coverage. |
| 3 | Public API and social channels | Fit into a larger stack and capture more sources. | Signed outbound lead/conversation events and one inbound connector at a time. |

Recommended first milestone: **website enquiry → owned lead → follow-up reminder**.
This creates an observable customer outcome using the current contact, inbox and
pipeline model. Improve WhatsApp correctness and mailbox connection alongside it;
they directly affect users already on the product.

## A website integration without another product silo

A widget/form sends to a dedicated public ingestion boundary; it must not expose
workspace APIs or provider credentials. A public site key identifies the workspace
but grants no read access. Validate allowed origins, impose rate/body limits, keep
visitor sessions isolated and give each submitted message a stable deduplication
ID. Persist via the same inbox application layer used by other adapters.

Add the new channel to database constraints and API/frontend contracts. Reuse
`channel_accounts`, `conversations`, `messages`, contacts and leads. Anonymous
visitor identity must be scoped to the website/session; do not infer that two
visitors are the same person from a display name. Link to an email/phone identity
only with an appropriate confirmation flow. Website FAQ retrieval, knowledge
import from a URL and website live chat are separate capabilities.

Website configuration can use existing account settings. Only introduce a new
table when there is a distinct lifecycle, such as expiring visitor sessions or
external CRM sync mappings. Booking appointments may likewise justify a table
when Inquiry actually owns availability and booking state; external booking links
do not require us to build a scheduling database first.

## Keep assistant replies separate from outreach

The reply assistant responds to a customer's latest inbound message in an
existing conversation. Outreach starts a business-initiated sequence for a
chosen audience. They have different permission, timing, stop, and reporting
rules, so an outreach campaign must not be represented as an assistant prompt or
a saved reply.

A first end-to-end outreach release should cover the whole lifecycle:

1. Define an audience from contacts and explicit consent/eligibility fields.
2. Compose an email or WhatsApp message using channel-specific saved content.
   WhatsApp sends may use only Meta-approved templates where required.
3. Preview recipients and show exclusions before launch; require an explicit
   launch action.
4. Schedule a durable campaign step and dispatch through the same provider
   adapter send capability used elsewhere.
5. Record delivery, bounce, reply, opt-out, and failure outcomes; stop future
   messages after a reply or opt-out according to campaign policy.
6. Bring replies into the shared inbox and report sent, delivered, replied,
   opted out, and failed counts.

That needs campaign and recipient/enrollment state, consent/unsubscribe rules,
and delivery analytics. Reuse channel accounts, credentials, adapters, contacts,
and the inbox for replies. Do not reuse the assistant draft queue or its
safe-auto gate. The current platform does not provide this outreach system.

## Channel adapter direction

Email and WhatsApp already have provider-specific adapters, with shared
conversation/message persistence above them. Extend this through narrow
capability interfaces rather than one interface that every provider must fully
implement: connect/verify, receive/sync, send, template lookup, and media can be
supported independently. A website form can implement inbound intake without
pretending to be an outbound sender. The adapter translates protocols; shared
application services enforce workspace ownership, deduplication, identities,
delivery state, and audit behavior.

## Skills in the product

There is no first-class user-created or installable skill system today. Approved
knowledge provides facts, assistant instructions provide channel policy, and
workflows provide deterministic automation; none grants an assistant new tools.
If skills are added, treat each as a versioned bundle with an explicit purpose,
input/output contract, permitted tool list, channel scope, review/publish state,
and execution audit. Start with a small curated catalog and one useful
end-to-end action instead of exposing arbitrary prompt editing as “skills.”

## Product packaging

| Package idea | Scope | Ship status |
| --- | --- | --- |
| Shared inbox | Email/WhatsApp, assignment, contacts, templates and SLA alerts. | Core behavior exists. Commercial packaging/pricing is a separate decision. |
| AI assistant | Approved knowledge, cited drafts, summaries and multilingual help. | Grounded drafts exist; summaries and translation are proposed. |
| Lead operations | Pipeline, qualification, follow-ups, website capture and booking outcomes. | Pipeline exists; the rest is proposed. |
| Connected operations | CRM/commerce/calendar integration, APIs and selective automatic actions. | Proposed. |

Prefer a predictable workspace plan with a seat band and transparent usage limits.
Price advanced work around identifiable value, such as active lead follow-ups or
booked consultations, after those outcomes are reliably measured. Avoid promising
automatic resolution, automatic booking or unlimited integrations in current copy.

The public site now gives integrations their own section and shows the next feature
directions. The authenticated channel screen continues to offer only implemented
email and WhatsApp connections.
