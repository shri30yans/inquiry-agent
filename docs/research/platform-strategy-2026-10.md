# Platform strategy: specialists, skills, knowledge and integration

Written 19 October 2026. Competitor facts come from public pages and third-party reviews read on this date; most pricing and performance figures are vendor claims or come from rival vendors' blogs, so treat them as directional. Nothing here was trialled hands-on. Retrieval techniques in section 6 are from the author's general knowledge and should be checked against current papers before building. This document proposes work; it does not describe shipped behavior. Shipped behavior is in `README.md`, `docs/architecture/` and `docs/product/rebuild-brief.md`.

## 1. Summary

Inquiry's architecture is already a differentiator: one handling path per message, deterministic known answers before AI, evidence-gated replies, versioned Agents, idempotent delivery. The market is converging on the same needs (testable agents, procedures, knowledge freshness, outcome reporting), but most vendors pair them with unpredictable pricing, long setup, or chat-only scope. The plan below keeps Inquiry's invariants and closes five gaps, in this order:

1. **Make the Agent legible** (trace panel, saved multi-turn simulations). Already Phase 1 in the rebuild brief; competitors treat this as table stakes.
2. **Knowledge that maintains itself**: sources with import and resync, hybrid retrieval, freshness, ranked gaps with one-click answers, suggested answers from resolved conversations.
3. **Skills**: reusable, versioned procedures an Agent follows (refund request, booking change, lead qualification), with actions behind the existing tool registry.
4. **Specialists without breaking one-path**: several scoped Agents per policy, with exactly one chosen per message by a recorded routing step.
5. **Ten-minute integration**: paste-a-URL onboarding, one-line widget (exists), platform plugins, an MCP server, and an HTTP action tool.

## 2. What the code does today

Verified by reading the repository on 19 October 2026 (no live providers or customers).

| Area | Today | Limit that matters |
| --- | --- | --- |
| Handling | Account-owned policies, many-to-many with channels; known answer first, optional Agent, else person | One Agent per policy path; no routing between Agents |
| Agent runtime | Bounded loop (8 steps, 85 s), six tools (`knowledge_search`, `contact_lookup`, `update_contact_field`, `request_contact_fields`, `create_or_update_lead`, `handoff_to_human`), evidence states, draft/publish/rollback snapshots | No customer-defined actions; tool list is fixed in code |
| Test mode | Single message, `Simulated=true`, not saved | No multi-turn, no saved suites, no regression gate on publish |
| Knowledge | Manual entries, draft/publish/archive, `review_by` and `expires_at`, Postgres FTS (`simple` config, weighted title/body/tags), top 3 chunks, unanswered-question log with repeat counts | Keyword-only retrieval, no import, no collections, no usage stats |
| Channels | Email IMAP/SMTP, WhatsApp Cloud API, website widget with origin allowlist, resume, signed identity | Install is copy-paste only; no plugins or SDK package |
| Platform | Outbound webhooks, audit events (no UI), usage budget in backend (no UI) | No public API keys, no MCP |

## 3. Competitors

| Product | What it does well | How it works | Setup and ease | Pricing shape | What it lacks (our opening) |
| --- | --- | --- | --- | --- | --- |
| Intercom Fin | Procedures (multi-step, natural language), Actions to back ends, simulations and batch testing, voice, many helpdesks | RAG over help center, PDFs, pages, snippets with a validation step | Claims under an hour | Per resolution, reported at $0.99, with assumed resolutions after 24 h of silence; $49 base off Intercom | Cost rises with success and bills are hard to forecast; assumed resolutions are disputed; output tracks content quality; roadmap now tied to Salesforce |
| Zendesk AI | Agent Builder, Knowledge Copilot (gap finding), Quality Score over 100% of interactions, MCP client and server, 40 connectors | Outcome-verified by a second model | Heavy suite; much still early access | Outcome-based with independent verification | Complexity and suite lock-in; features gated by plan and access stage |
| Sierra | Journeys, Agent SDK, Ghostwriter (agents from SOPs and transcripts), simulations, regression tests | No-code studio plus TypeScript SDK | 4 to 10 weeks, sales-led | Custom, reported six-figure minimums | No self-serve, no free trial, no helpdesk |
| Decagon | Natural-language Agent Operating Procedures compiled to code, Watchtower QA, simulated personas, A/B tests, versioning | AOP Copilot drafts procedures | 3 to 6 weeks with forward-deployed engineers | Reported $50K platform fee plus usage | Large single AOP files get hard to debug; integrations need developers; escalations billed on the conversation model |
| Ada | Broadest channels and languages, playbooks, answer A/B tests | Reasoning engine over intents | Weeks to months | Per conversation plus platform fee | Weak multi-step testing; charged per conversation regardless of outcome |
| Tidio (Lyro) | Fast widget install, Shopify and WordPress apps, 120+ integrations, playground | Knowledge from FAQs, crawl (capped), Q&A pairs | Widget in minutes, quality takes longer | Three separate metered pools; Lyro per conversation | Crawl capped at 60 pages; files gated to Plus; cannot learn from past chats; no voice |
| Crisp (Hugo) | Chat-first, knowledge base, triggers, CRM connectors | Credits per conversation | Quick | Plans from $45 with monthly AI credits that expire | Seat cliffs; Hugo goes silent when credits run out; weaker for email |
| respond.io | Messaging-led CRM, AI Agents with skills and knowledge, workflows, test panel | Instructions plus skills plus actions | Moderate | Plan-based | Broad menu; workflow graphs add complexity |
| Chatwoot (Captain) | Open source inbox with AI assistant and copilot | Documents and FAQs as knowledge | Self-host or cloud | Open-source core | Smaller AI feature set (not re-verified this pass) |

### Patterns across the field

- **Procedures in plain language** are the center of gravity (Fin Procedures, Decagon AOPs, Sierra Journeys, respond.io skills).
- **Simulation and regression testing** separate enterprise tools from the rest, and the weakest products lack it.
- **Knowledge ops** (gap detection, freshness, suggested content) is where Zendesk and Intercom are investing now.
- **Agent-generated agents** (Ghostwriter, AOP Copilot, Zendesk Agent Copilot) lower authoring effort.
- **Interoperability** (MCP client and server) is arriving in the large suites.

### What they miss, and how Inquiry can answer it

| Gap | Inquiry answer |
| --- | --- |
| Unpredictable cost, disputed "assumed" resolutions | Predictable plans with included volume and a hard cap that hands off to a person instead of going silent; no assumed outcomes. Pricing numbers remain an owner decision. |
| AI may guess when it should not | Deterministic known answers first, evidence-gated replies, unmatched goes to a person. Already built; make it visible. |
| Months-long, sales-led setup for good agents | Paste a URL, get draft knowledge and known answers to approve, test, go live in one sitting. |
| Large opaque procedure files | Small named skills, each versioned and tested separately, composed by an Agent. |
| Chat-only or helpdesk-only | Email, WhatsApp and website in one inbox already; keep it. |
| Closed ecosystems | Public API keys, webhooks (built), MCP server, HTTP actions with an allowlist. |
| No proof that a change is safe | Saved simulations run automatically on publish; publish blocked on regressions. |

## 4. Target flow end to end

```
inbound -> channel adapter -> conversation (shared inbox)
        -> handling policy resolves ONE path
             1. rules (escalation, approval)           -> person / approval
             2. known answer                           -> send
             3. router picks ONE specialist Agent      -> recorded routing step
                  specialist runs bounded loop with its skills, tools, knowledge scope
                  -> evidence gate -> auto-send | draft for approval | handoff
             4. otherwise                              -> person
        -> delivery (reserve intent -> provider send -> record outcome)
        -> learning loop: gaps, suggested answers, simulations from real conversations
```

The router replaces "run the Agent". It selects one specialist or none; it never fans out. This preserves the AGENTS.md rule to resolve exactly one handling path and never run assigned Agents in parallel.

## 5. Specialists

### Definition

A specialist is an existing Agent with a narrower scope. Add what makes it selectable and bounded:

- **Role description** (one paragraph, also used by the router and shown in the UI).
- **Knowledge scope**: one or more collections (section 6); retrieval is filtered to them.
- **Skills** attached (section 7) and an **allowed tool list** (exists as `allowed_tools`).
- **Qualification fields** (exists) and its own **safety rules** (exists).
- **Test suite**: saved simulations that must pass to publish.

Examples for a service team: Bookings, Billing and refunds, Pricing and quotes, New enquiries (qualification and lead creation).

### Routing (deterministic first)

1. Policy-level **routing rules** map conditions to a specialist: channel, keywords, language, known contact segment. Evaluated in order; first match wins.
2. If none match and the policy allows classification, a **single small model call** returns `{specialist_id | none, confidence, reason}` against the list of role descriptions. Below a threshold, or `none`, the message goes to a person.
3. The decision is stored as evidence on the message (rule or classifier, chosen specialist, confidence), so it is inspectable in the trace panel and cannot be regenerated.
4. A human takeover ends routing for that conversation; changing specialist mid-conversation is an explicit staff action.

### Data model sketch

Additive migrations starting at `0038` (the next free number). Final names are for the implementer.

- `agent_roles(agent_id, description, version)` or columns on the published snapshot, so the role is part of the immutable version.
- `policy_routes(org_id, policy_id, position, condition jsonb, agent_id)` with a composite tenant key and a CHECK that condition shape is valid.
- Routing evidence appended to the existing evidence record (`router: {method, agent_id, confidence}`).

### Acceptance

For any message, the stored evidence names exactly one specialist or none; a replayed message with unchanged rules selects the same specialist; the router can never choose an Agent that is not published and assigned to the policy.

## 6. Knowledge base

### Gaps in the current design

Keyword search with the `simple` text-search configuration misses paraphrases ("money back" versus "refund") and returns only three chunks. Entries are flat, unscoped and written by hand, and there is no way to see which entries earn their keep.

### Proposed design

1. **Sources**: a source is a URL, sitemap, uploaded file or manual entry. Each has a status (completed, in progress, error, partial), last synced time, and resync schedule. Importing creates *draft* entries for review; nothing becomes answerable until published (consistent with "approved knowledge only").
2. **Safe crawling**: fetch through an allowlisted egress path, block private and link-local addresses after DNS resolution and on every redirect, cap size, pages, depth and time, respect robots rules, and store the fetched snapshot. This is the SSRF risk already noted in `docs/research/competitor-analysis.md`.
3. **Chunking with context**: split published entries into passages and prepend a short title and section context to each passage before indexing, so a chunk like "Fees apply after 24 hours" carries its policy name. (Anthropic has published results for this approach; verify current numbers before relying on them.)
4. **Hybrid retrieval**: keep Postgres FTS for exact terms, add `pgvector` embeddings for meaning, merge by reciprocal rank fusion, optionally rerank the top candidates. Keep it behind the existing `KnowledgeSearch` port so the runtime does not change. Return more candidates internally than are shown to the model, and cite only chunks actually used.
5. **Collections**: group entries and attach collections to specialists.
6. **Freshness**: `review_by` and `expires_at` exist; add reminders, a "stale" filter, and automatic hold of answers that rely on expired entries (partly built in the send-time recheck).
7. **Gaps to answers**: the unanswered log already exists. Rank by repeat count, show the customer's wording, and offer "draft an answer from the team's reply" using the human response to that conversation, always requiring publication.
8. **Per-entry usage**: count retrievals, citations in sent replies, and handoffs after citation; show which entries are unused, wrong-prone or heavily relied on.
9. **Retrieval tests**: a small set of question-to-expected-entry pairs per workspace, run on every import or edit, so quality regressions are visible.

### Order

(7) and (8) first (data exists, UI missing), then (1), (2), (6), then (3) to (5) with an evaluation set to prove retrieval improved before switching defaults.

## 7. Skills

### What a skill is

A named, versioned procedure an Agent can follow: when it applies, what to collect, what to check, what to do, and when to stop and hand off. Competitors express this as Procedures, AOPs, Journeys or skills; Inquiry's version stays small and testable.

### Shape (illustrative)

```
name: refund_request
applies_when: Customer asks for money back for a service already paid for.
collect: [order_reference, reason]            # typed fields, asked via request_contact_fields
steps:
  - Look up the booking with the contact.
  - Quote the refund policy from knowledge (collection: policies) and cite it.
  - If the booking is within the refund window, create a refund draft for approval.
  - Otherwise explain the policy and offer a teammate.
actions: [create_or_update_lead, handoff_to_human, refund_draft]   # tools this skill may call
approval: required before any customer-visible commitment
stop_and_handoff_if: [customer is angry, amount above limit, evidence unknown or failed]
tests: [simulation ids]
```

### Rules

- A skill is guidance to the bounded loop, not a free-running workflow engine. It adds instructions, required fields and permitted tools; the existing evidence and disposition gates still decide what is sent.
- Skills are included in the Agent's published snapshot, so rollback restores them with the Agent.
- Every skill needs at least one saved simulation to be published.
- **Authoring help**: generate a draft skill from a pasted procedure or a few resolved conversations, always shown for edit and test before use. This is the Ghostwriter and AOP Copilot idea, with review required.

### Actions (customer systems)

Add one generic **HTTP action** tool declared in settings: name, method, URL on an allowlist, input schema, auth held in encrypted secrets, timeout, and whether it needs approval. The runtime exposes it like any other tool with the same request ID, evidence and simulation behavior. Timeouts are recorded as `unknown`, which already forces handoff. This gives customers integration without code in this repository and without arbitrary network reach.

## 8. Easier integration

Target: a new team has a working, tested Agent in one sitting.

1. **Onboarding**: enter a website URL, review drafted knowledge and known answers, run suggested test questions, connect one channel, go live. Reuses sections 6 and 7.
2. **Website**: one-line widget (exists). Add copy-ready snippets per framework and a **live check** on the Install page that confirms the widget loaded from an allowed origin (diagnostics exist; surface a pass/fail).
3. **Plugins and packages**: an npm package wrapping the widget (`init`, `identify`, `reset`), then WordPress and Shopify apps. Sequence by customer demand; these are the install paths small teams already use.
4. **API keys**: scoped, revocable keys for the staff API (conversations, contacts, knowledge). Today the staff API uses sessions only.
5. **Webhooks**: built; add a signed-payload guide, a test-delivery button and replay.
6. **MCP server**: expose read access to conversations, contacts and knowledge to external AI tools, and later write actions behind approval. Zendesk has announced both an MCP client and server, so this is becoming an expectation.
7. **Zapier or n8n connector** over the webhooks and API keys, which covers the long tail without writing adapters.
8. **Channels**: keep email, WhatsApp, website. Add Instagram and Messenger only after the adapter checklist (identities, webhooks, receipts, idempotency) is met.

## 9. Pricing principles (decision for the owner)

Pricing is undecided in `PRODUCT.md`. Market evidence suggests: publish plans, include a monthly AI allowance, show remaining volume in the product, cap hard with a handoff rather than silence, and never bill outcomes the customer did not confirm. Numbers are a business decision and are deliberately not proposed here.

## 10. Roadmap

Ordered by value over effort, each phase shippable and tested. Follow AGENTS.md: one canonical path, remove what is replaced.

| Phase | Scope | Acceptance |
| --- | --- | --- |
| A | Agent trace panel; ranked gaps on Today and Knowledge; per-entry usage | For any AI draft, staff see sources, tools and why it was held, from stored evidence |
| B | Saved multi-turn simulations; run on publish; block on regression | Publishing an Agent with a failing saved simulation is refused with the failing case shown |
| C | Knowledge sources: URL, sitemap, files; safe fetch; draft-for-review import; freshness reminders | Importing a site creates drafts only; private addresses and redirects to them are rejected in tests |
| D | Skills (data model, editor, snapshot inclusion, simulations); HTTP action tool | A skill-using Agent can be tested, published and rolled back; action timeouts force handoff |
| E | Specialists: roles, collections, policy routes, recorded routing step | One specialist or none per message; replay gives the same choice |
| F | Hybrid retrieval behind the existing port, proven on workspace evaluation sets | Retrieval tests improve versus keyword-only on the same set before it becomes default |
| G | Onboarding from a URL; npm widget package; API keys; MCP server; usage cap UI | A new workspace reaches a tested live Agent without reading docs |

## 11. Homepage claims versus shipped code

The redesigned homepage (`apps/web/src/landing`) only claims what the code does today.

| Claim on page | Backing |
| --- | --- |
| Known answers sent word for word before AI | `internal/handling`, README |
| Agent replies only from published knowledge and cites it | `internal/agents/reply_policy.go`, `docs/architecture/agents-and-runtime.md` |
| Test an Agent without sending anything | `agents.TestScenario`, `Simulated=true` |
| Publish and roll back versions | `agent_versions`, activation records |
| Collects missing details, creates the lead | `request_contact_fields`, `create_or_update_lead` |
| Take over and the Agent stops | Handling and takeover logic in the inbox |
| One-line widget, allowed origins, signed identity, visitor API | `docs/website-api.md` |
| Knowledge import | Labeled "next"; not built |
| Specialists, skills, MCP, plugins | Not claimed; proposed here |
| Pricing | "Not published yet" |

## 12. Sources and limits

Pages read on 19 October 2026:

- [Intercom Fin guide (getmacha)](https://www.getmacha.com/blog/intercom-fin-ai-agent-complete-guide), third-party; pricing and complaints are secondhand.
- [Fin Procedures and Simulations update (createwith)](https://createwith.com/tool/intercom/updates/intercom-unveils-major-updates-to-fin-procedures-and-simulations), thin summary of a social post.
- [Zendesk Relate 2026 (CMSWire)](https://cmswire.com/customer-experience/zendesk-unveils-autonomous-ai-workforce-at-relate-2026); several features were early access.
- [Sierra vs Decagon vs Ada (fin.ai)](https://fin.ai/learn/sierra-vs-decagon-vs-ada), published by Intercom, a competitor; treat comparative claims as unverified.
- [Tidio AI guide (My AskAI)](https://myaskai.com/blog/tidio-ai-complete-guide-2026), published by a competitor.
- [Crisp pricing (Drag)](https://www.dragapp.com/blog/crisp-pricing/), published by a competitor.
- Existing repository research: `docs/research/competitor-analysis.md`, `docs/research/review-insights.md`, `docs/product/rebuild-brief.md`.

Not fetched (access prompts timed out): respond.io's AI agent docs, Chatwoot Captain docs, Anthropic's retrieval and agent-design articles, and Magic UI's component list. Those rows and techniques rely on earlier repo research or general knowledge. No competitor product was trialled; no customer interviews exist.
