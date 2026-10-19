# Rebuild brief: product, UI and feature parity

Status of evidence: competitor claims below come from public marketing pages read on 17 Oct 2026 (Intercom, Crisp, respond.io, Tidio, Front, Wati, Chatwoot) and the repo's [competitor analysis](../research/competitor-analysis.md). They are *marketed* capabilities, not trial-verified. "Built / Partial / Missing" describes this repository's code, found by reading and searching it; it does not establish live provider behavior. No customer validation exists yet.

## 1. Direction

Inquiry is an omnichannel inquiry-handling product (website, WhatsApp, email) for small teams. This supersedes the "website is the primary channel" line in `product-design.md`, which must be updated in Phase 0.

- **Unit of work:** the *inquiry* — something arrives on any channel, is answered or handed off, followed up, then resolved or converted, with nothing lost.
- **Proposed headline (needs owner approval):** "Every inquiry answered. Whatever channel it arrives on. Nothing lost."
- **Why we can win:** omnichannel inbox + AI is table stakes for all seven competitors. Our defensible proof is already in the architecture: one handling path per message, deterministic known answers before AI, idempotent delivery with reconciliation of uncertain sends, human takeover that stops the bot, bounded retrieval. The UI must make those guarantees *visible*.
- **Principle for the UI:** humans are ink, machines are color ([design system](design-system.md)). The agent is never a black box: every AI action has an inspectable trace.

## 2. Where the product hides its own value

Brutal audit of exposure (search-level signal; verify each before building):

| Finding | Evidence | Fix |
| --- | --- | --- |
| Agent evidence and tool activity exist in the runtime but there is no trace UI | `internal/runtime/evidence.go`, `Simulated` loop flag; no trace component in web | Agent trace panel (Phase 1) |
| Unanswered-question log exists; only reachable inside the Knowledge page | `knowledge.ListUnanswered/ResolveUnanswered`; web references in `KnowledgePage` only | Ranked gaps surface on Home and Knowledge (Phase 1) |
| Test scenario is single-message and unsaved | `agents.TestScenario` | Multi-turn saved simulations (Phase 1) |
| Backend references AI budget; no UI | `budget` in 12 Go files, 0 web files (verify what it enforces) | Usage and cap page (Phase 2) |
| Audit data exists; no UI | `audit` in 25 Go files, 0 web files | Audit log view (Phase 3) |
| Handling is five sub-pages exposing the data model (rules, policies, escalations, agents, knowledge) | `HandlingOverview.tsx`, `router.tsx` | One "Assistant" area; policy/agent as advanced (Phase 2) |
| Channel setup is split across four routes (channels, handling, install, widget) | `router.tsx` | One guided flow per channel (Phase 2) |
| Channel health (last inbound, sync failures, backlog) is only partly visible | Home "Needs fixing" panel | First-class channel health (Phase 2) |
| Landing page is hand-written CSS, sells "thoughtful conversations", has no product depth | `landing/landing.css`, `Site.tsx` | Tailwind rebuild around the real flow (Phase 4) |
| Two token layers and dead duplicate token file | fixed in this change (see §8) | done |

## 3. Target information architecture

Sidebar groups by job, not by data model:

- **Today** — what needs a person now: needs reply, waiting on customer, overdue, at risk, plus channel health and agent gaps.
- **Inbox** — one list, one filter bar, saved views; thread with customer context and agent trace.
- **People** — one person across channels, with identity, history, fields, lifecycle; **Leads** is a saved view over people, not a parallel object.
- **Assistant** — Knowledge (sources, freshness, gaps), Behavior (agents, known answers), Safety and handoff, Simulations, Usage.
- **Channels** — one guided setup and health page per channel; assignment of a handling policy per channel.
- **Insights** — outcomes with definitions, drill-down to conversations.
- **Settings** — Team, saved replies/templates, integrations and webhooks, audit log, billing.

Canonical routes, API contracts and persistence stay governed by AGENTS.md: no legacy routes or redirects; remove replaced pages, callers, tests and docs in the same change.

## 4. Feature parity matrix (end to end)

Priority: **P0** credibility, **P1** table stakes, **P2** parity later, **No** deliberately not building now. Source = who markets it.

### Channels and ingestion
| Capability | Source | Repo | Pri |
| --- | --- | --- | --- |
| Email (IMAP/SMTP) | all | Built | — |
| WhatsApp Cloud API | respond.io, Wati, Chatwoot | Built | — |
| Website widget with origin-scoped sessions, signed identity | Crisp, Intercom, Tidio | Built | — |
| Persistent visitor resume across sessions | Crisp | Partial (tab-scoped, 24h) | P1 |
| Per-channel health and alerts | evidence (missing messages) | Partial | P0 |
| Instagram / Messenger | respond.io, Tidio, Wati, Chatwoot | Missing | P2 |
| Voice / phone | Intercom, Chatwoot | Missing | No |
| Slack and other team channels | Intercom | Missing | P2 |

### Inbox and collaboration
| Capability | Source | Repo | Pri |
| --- | --- | --- | --- |
| Shared inbox, assignment, status, priority, saved views | all | Built | — |
| Private team notes | respond.io, Front | Built | — |
| @mentions in notes, collaborators | respond.io, Front | Missing | P1 |
| SLA and escalation queue | Front, Intercom | Built | — |
| Snooze / reopen rules | Front | Missing | P1 |
| Round-robin / load-based assignment, business hours | respond.io, Crisp | Missing | P1 |
| Teammate presence | Crisp | Built | — |
| Saved replies and approved WhatsApp templates | all | Built | — |
| Attachments | all | Built (verify UX) | P1 |
| Collision indicator, typing, live updates | Front, Intercom | Missing/Partial | P1 |
| Command palette | — | Built | — |
| Copilot for teammates (summarize, draft, rewrite) | Intercom | Missing | P2 |
| CSAT after resolution | Intercom, Chatwoot | Missing | P1 |

### People and leads
| Capability | Source | Repo | Pri |
| --- | --- | --- | --- |
| Contacts with linked identities and merge | Crisp, respond.io | Built | — |
| Lead pipeline | respond.io | Built | — |
| Avatars, company, visitor context (page, UTM) | Crisp, Intercom | Missing | P0 |
| Typed custom fields, lifecycle events, segments | respond.io, Crisp | Missing | P1 |
| Import / export with validation | all | Partial | P1 |
| HubSpot / CRM sync | respond.io, Crisp | Missing | P2 |

### Knowledge
| Capability | Source | Repo | Pri |
| --- | --- | --- | --- |
| Manual entries with draft/publish/archive, bounded FTS retrieval | all | Built | — |
| Sources tree, content table, per-item usage and performance | Intercom | Missing | P0 |
| Freshness, review dates and expiry | evidence | Missing | P0 |
| Gap detection ranked by frequency, one-click answer | Intercom | Partial (log + resolve, thin UI) | P0 |
| URL crawl and file import with resync and status | respond.io, Intercom | Missing | P1 |
| Third-party sources (Confluence, Guru, Notion) | Intercom | Missing | P2 |
| Public help center | Intercom, Chatwoot | Missing | P2 |

### Agent and handling
| Capability | Source | Repo | Pri |
| --- | --- | --- | --- |
| Deterministic known answers before AI | — (our differentiator) | Built | — |
| One handling path per message; policies shared across channels | — | Built | — |
| Agent drafts, versions, tool loop with evidence gates | Intercom, respond.io | Built | — |
| Visible agent trace (sources, tools, handoff reason) | Intercom | Missing UI | P0 |
| Multi-turn saved simulations gating publish | Intercom, respond.io | Partial | P0 |
| Approval in thread: agent asks a teammate, evidence indicator, approve/edit | Intercom | Partial (draft review) | P1 |
| Human takeover stops AI; explicit resume | evidence | Built | — |
| Escalation rules with owner and deadline | Front | Built (no edit API) | P1 |
| Qualification: ask for missing fields, store typed | respond.io | Partial | P1 |
| Message rules | Crisp, respond.io | Built | — |
| General workflow graph | respond.io, Crisp | Missing | No |
| Proactive website triggers | Crisp | Missing | P2 |
| Broadcasts and campaigns | Wati, respond.io | Missing | No until consent, opt-out and window safeguards exist |
| Multi-agent routing | Intercom | Missing | No (one path per message) |

### Insight, trust, platform
| Capability | Source | Repo | Pri |
| --- | --- | --- | --- |
| Response, resolution, SLA, AI draft metrics | all | Built | — |
| AI usage ledger and hard monthly cap with handoff | evidence (cost) | Backend partial, no UI | P0 |
| Outcome reporting with definitions and drill-down | Intercom, Tidio | Partial | P1 |
| Gap and recommendation reporting | Intercom | Missing | P0 |
| Outbound webhooks | Crisp | Built | — |
| Audit log UI, roles, invite links | Front | Backend partial | P1 |
| SSO/SAML, SOC 2 evidence, data residency | Front, respond.io | Missing | P2 |
| Billing, plans, public pricing | all | Missing | P0 for launch |
| Mobile experience (responsive PWA first) | all | Partial | P1 |
| Onboarding: first reply in minutes with live test | Tidio, Crisp | Partial (checklist) | P0 |

## 5. Phases

Each phase ships working software, updates tests and docs, and removes what it replaces.

**Phase 0 — Foundation (done in part, §8).** Single token system with enforced contrast. Remaining: update `product-design.md` and `information-architecture.md` to the omnichannel direction; create the shared marketing component folder; add `motion` only when Phase 4 needs it.

**Phase 1 — Make the agent legible.** Trace panel in inbox draft review and simulator; ranked knowledge gaps with one-click answer; multi-turn saved simulations required before publish; avatars and visitor context in the contact panel. Acceptance: for any AI draft a teammate sees sources used, tools called, and why it was sent for review or escalated, from stored evidence, never regenerated.

**Phase 2 — Reshape the app.** Today view; Assistant area replacing the five handling pages; guided per-channel setup with health; Knowledge hub (sources, freshness, usage); usage ledger and cap UI; inbox filter-bar and thread-toolbar cleanup. Acceptance: a new user connects a channel, adds knowledge and sees a simulated reply in a few minutes without learning "policy" or "agent" vocabulary.

**Phase 3 — Table-stakes gaps.** Mentions, snooze, assignment rules and business hours, CSAT, typed fields and segments, URL/file knowledge import, escalation-rule editing, audit log, persistent visitor resume.

**Phase 4 — Public site on Tailwind (done; see §8).** Delete `landing.css`; one routing and styling system. Hero as a Fin-style auto-advancing explainer using the real flow: chat frame plus agent trace on the left, progress-bar tab list on the right. Tabs: message arrives on any channel; known answer, then AI with source, then person; missing details collected and handoff with summary; gaps surfaced to fix. Proof section for the trust guarantees. Honest pricing. Autoplay has a pause control and reduced-motion static state; the trace shows only steps the product performs. Magic UI and 21st.dev components are installed through the shadcn registry into a separate marketing folder, with colors rewritten to tokens.

**Phase 5 — Expand deliberately.** Copilot, HubSpot, additional channels, proactive triggers, help center — each only after pilot evidence.

## 6. Prompt for a build agent

Two self-contained prompts point back to this brief and do not duplicate it: [redesign-prompt.md](redesign-prompt.md) for the shell, navigation, content editing (replies and templates) and screen UX, and [prompt.md](prompt.md) for new capabilities (agent trace, gaps, simulations, usage cap, source import).

## 7. Open decisions for the owner

1. Approve or replace the headline in §1.
2. Primary buyer segment (the brief assumes small service businesses, an inference from the competitor gap and a WhatsApp-skewed evidence sample).
3. Whether AI cost cap is a launch commitment (backend support must be verified first).
4. Whether Leads stays a separate nav item or becomes a saved People view.

## 8. Changed so far

- **Foundation (done).** `theme.css` is the only token source: warm-paper neutrals, ink primary, `ai` accent, state and private-note roles, radius/elevation/motion scales, monospace font, light and dark. `theme.test.ts` enforces WCAG AA for 25 text pairs and 4 boundary pairs in both themes. Removed `tokens.css` and the legacy alias layer. `Badge` gains `ai | success | warning | info | note` and is now an inline `span`, so it can sit inside paragraphs and headings without breaking hydration.
- **Public site (done, Phase 4 pulled forward).** Rebuilt on Tailwind with `landing.css` deleted. Hero explainer (chat frame, "What Inquiry did" trace, auto-advancing tabs with pause control), per-message handling path, control cards, guarantees, animated channel diagram, FAQ. Routes are now `/`, `/product`, `/product/channels`, `/product/assistant`, `/product/inbox`, `/pricing`, `/docs`; `/product/ai-agent` and `/product/widget` are removed. One shared `PublicHeader` in `shared/marketing` serves the site and the auth pages. Magic UI `animated-beam` and a static `DotPattern` are retokenized and reduced-motion aware. A hydration test guards every prerendered route.
- **Messaging reset (done).** The landing page is organized around four promises: instant answers with a deadline on everything else, answers when nobody is there (24/7), answers you can trust (checked before sending), and answers from everywhere (one knowledge base for every channel). Each maps to code: known answers and escalation SLAs; `safe_auto` replies and the configured follow-up message; the grounded-answer check in `agents/reply_policy.go` (auto-send only when the reply is quoted from one retrieved, cited, approved entry); shared published knowledge. **Importing from websites, files and third-party sources is not built**, and the page labels it "next".
- **Palette and type (done).** Cream paper, ink and ultramarine; teal for info; Bricolage removed; Source Serif 4 added; display headings regular weight. See [design-system.md](design-system.md).
- **Demo copy is example data.** The trace lines name checks the pipeline performs, but the trace *panel* in the app is Phase 1 and does not exist yet. No handoff-summary claim is made because none is verified in code.
- **Not done:** no signed-in screen has been restructured; pricing is honestly "not published".
