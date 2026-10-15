# Product strategy

Research date: 2026-10-13. Pricing and feature claims come from vendor pages and third-party comparisons (many written by competitors); treat figures as directional. Sources are listed at the end.

## Problem

Small service businesses (3–30 people) run customer work across a shared mailbox, two or three personal WhatsApp phones and a spreadsheet of leads. Nobody knows who is replying, urgent messages are found the next morning, and follow-ups depend on memory. The AI tools now sold to them either only suggest text or act without anyone checking, and they bill in ways the owner cannot predict.

The job to be done: **make sure every customer gets an owner, a correct answer and a follow-up, without the owner becoming a software administrator, and with proof of what happened.**

## What current products fail to deliver

| Gap | Evidence | Who it affects |
|---|---|---|
| **Outcomes you can verify.** "Resolved" often means the customer went quiet. | Intercom bills a resolution when the customer is silent for 24h (community thread "Fin's flawed resolution assumption"); HubSpot counts no handoff in 72h. | Intercom, HubSpot, Zendesk customers |
| **Autonomy that is earned per action.** Products are copilot or autopilot, rarely "draft → approve → auto for a defined class". | Lindy reviews report emails sent to the wrong recipients; the Air Canada ruling makes businesses liable for bot answers. | Lindy, Zapier Agents, Fin |
| **Loud failure.** Automations stop silently. | Zapier community: "How do you catch a zap that silently stopped"; expired auth while the dashboard showed no issues. | Zapier, Make, n8n |
| **Predictable pricing for 1–10 seats.** Seats plus credits plus per-resolution plus BSP markup. | Lindy credit exhaustion mid-month (1.7 Trustpilot vs 4.9 G2); WATI ~20% markup on Meta utility rates; Front/Copilot per-seat AI add-ons. | Lindy, Make, WATI, Front |
| **Email and WhatsApp in one record with leads attached.** | SMBs stitch Front or Missive + WATI + a CRM + Zapier. | Most SMBs with both channels |
| **An audit trail for agent actions.** | No surveyed SMB product shows what the agent saw, why it acted and whether it worked (inference from absence). | Everyone |
| **Time to value.** Builders (respond.io, n8n, Make) need configuration before anything useful happens. | respond.io's builder "powerful but not plug-and-play". | respond.io, n8n, Make |

Platform shifts that matter: Meta charges for service messages beyond 1,000 per number per month and for utility templates from 2026-10-01, and has restricted general-purpose AI assistants on the WhatsApp Business Platform since 2026-01-15 (business-specific agents are allowed).

## Positioning

**Inquiry is the shared inbox for email and WhatsApp where every customer gets an owner and an answer, AI can send bounded replies from facts you approved, and every send or handoff is recorded.**

Why this, not "all-in-one": the differentiator is *trustworthy delegation*. Channel modes keep review as the default while allowing short knowledge-backed answers and clarification questions to send automatically when an owner opts in. Unsupported or sensitive cases route to a person, sends are idempotent, uncertain deliveries require reconciliation, and automations keep full traces.

Positioning maps used (see research notes):

- Single-channel ↔ cross-channel × individual ↔ shared operations: Inquiry sits cross-channel/shared with Front and respond.io; Front lacks WhatsApp depth and SMB pricing, respond.io lacks email depth and simplicity.
- Read-only assist ↔ permissioned action with verifiable outcome × builder ↔ ready-made: Inquiry targets permissioned/ready-made, an empty quadrant for SMBs.

Substitutes to beat: personal WhatsApp plus a shared Gmail, a spreadsheet, an outsourced assistant.

## Initial customer

Score (1–5: repetitive comms / fragmentation / willingness to pay / low automation risk / time to value):

| Segment | Score | Why |
|---|---|---|
| Real-estate brokers and property managers (India, UAE, UK) | 22 | WhatsApp-heavy lead flow, email for documents, clear outcome (viewing booked). |
| Education, coaching and immigration consultancies | 22 | High-volume repeat enquiries, document chasing by email, long follow-up cycles. |
| Clinics and aesthetics front desks (admin only) | 20 | Clear outcomes; medical content limits autonomy. |
| Home services and trades | 20 | Quotes and scheduling; US competition (Ressl AI). |

Recommendation: start with **real-estate agencies and consultancies** that already use email plus WhatsApp. Keep the platform horizontal; express the vertical through recipes, knowledge templates and copy, not code.

## Pricing principle (decision pending)

Flat per workspace with a seat band, no per-resolution fees, and WhatsApp billed by Meta directly with no markup (already true: customers connect their own WABA). Numbers are a business decision not yet made.

## Roadmap

Ordered by what a paying agency needs first. "Done" items shipped in this codebase as of the research date.

1. **Trust foundation (done):** idempotent sends with intent records and reconciliation; contact resolution on inbound; single-use link-based team invites and roles; automation runtime that stores traces and skips paused backlog; draft retry backoff; workspace health.
2. **Identity and transactional email (in progress):** encrypted retryable email outbox, SES/SMTP/console adapters, and signed SES bounce/complaint suppression are implemented; account recovery, email verification, session controls, login abuse protection, invite delivery, and notifications remain.
3. **Follow-ups and tasks:** a follow-up date on conversations and leads that creates a due item and a reminder; "waiting on customer" timers. This is the most-requested outcome in the segment and needs a small job scheduler.
4. **Native Gmail and Microsoft 365** via OAuth with push (Pub/Sub, Graph subscriptions) to remove app passwords and polling latency.
5. **WhatsApp completeness:** template sync from Meta with approval status, 24-hour window enforcement with template fallback, inbound media, start a conversation from a contact.
6. **Earned autonomy:** per-category policy (suggest → approve → auto) for low-risk replies such as opening hours, with a weekly review of auto-sent replies and one-click revert to approval.
7. **Durable job layer (shipped):** one PostgreSQL queue table supports leases, `SKIP LOCKED`, idempotency, explicit queued/retry/dead status, backoff and operator replay. Inbox processing, mailbox sync and maintenance sweeps use it. Customer reply delivery stays on its message state machine so an uncertain provider result is never blindly resent.
8. **Outcome reporting:** "replies sent within SLA", "leads followed up", "viewings booked" per week, the value story for renewal.

## Sources

Lindy pricing and reviews: getmacha.com/blog/lindy-ai-pricing-explained; hackceleration.com/labs/review/lindy. Zapier: eesel.ai/blog/zapier-subscription; community.zapier.com (silent zap, expired auth threads). Make: help.make.com (2026 token pricing). n8n: toolradar.com/blog/n8n-pricing-2026. Front, Missive, Hiver: myaskai.com, dragapp.com, eesel.ai pricing posts. Intercom Fin: gleap.io/blog/intercom-fin-ai-pricing-2026; community.intercom.com "Fin's flawed resolution assumption". Zendesk, Freshdesk, HubSpot, Zoho: eesel.ai and resolve247.ai pricing posts. respond.io: respond.io/blog/whatsapp-pricing-change-2026. WATI: costbench.com hidden costs; Capterra reviews. Meta AI provider policy: developers.facebook.com WhatsApp pricing and AI providers. Air Canada and hallucination incidents: socialintents.com. Startups: Ressl AI (YC W26), Darwin AI, Wassist, CodeWords, AgentMail.
