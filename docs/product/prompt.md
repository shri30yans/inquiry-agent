# Build prompt: rebuild the Inquiry product and its features

Paste everything below the line into a fresh agent session. It is self-contained and is the canonical prompt for new capabilities. Navigation, shell, the editing pattern for replies and templates, and the layout of Today, Inbox, Assistant, Channels and People are owned by [redesign-prompt.md](redesign-prompt.md); run its Phases R1 and R2 first.  [rebuild-brief.md](rebuild-brief.md) holds the reasoning, audit and the full parity matrix it refers to.

---

You are rebuilding Inquiry's signed-in product (`apps/web`, plus the Go domains it needs) from first principles. Work one phase at a time, ship each phase green, and stop at the end of a phase to report.

## 0. Read first, in this order

1. `AGENTS.md`: engineering standards and canonical-path rules. They override anything below.
2. `docs/product/design-system.md`: tokens, color roles, states, accessibility.
3. `docs/product/rebuild-brief.md`: direction, audit (§2), target navigation (§3), parity matrix (§4), phases (§5).
4. `docs/architecture/blueprint.md`, `docs/architecture/message-flow.md`, `docs/architecture/agents-and-runtime.md`, `docs/product/information-architecture.md`.
5. `apps/web/src/landing/` and `apps/web/src/shared/marketing/`: the finished public site and the visual language it established (reference only; do not change it).

## 1. Product

Inquiry handles inquiries from **website, WhatsApp and email** for small teams. Every inbound message resolves to **exactly one handling path**: escalation rule, then deterministic known answer, then an optional single Agent, then the policy's human or alert outcome. Never run Agents in parallel. A person's reply stops the AI until resumed. Sends are reserved and idempotent; uncertain sends are reconciled, never retried blindly. The product's promise is **every inquiry answered, on any channel, nothing lost**, and the UI's job is to make the system's work and guarantees visible.

## 2. Design language (non-negotiable)

- **Humans are ink; machines are color.** Teammate and customer content, primary actions and navigation are neutral. The single accent, `ai`, marks machine-authored content, agent activity and traces. Private notes use `note-muted`. State uses `success | warning | info | destructive`. One meaning per color.
- Semantic tokens only (`bg-card`, `text-muted-foreground`, `bg-ai-muted`, `Badge` variants). Never hex values, palette classes, a second stylesheet or per-component radius/shadow. Tailwind 4 + shadcn/ui is the only component system. Add a token only by editing `theme.css` and `theme.test.ts` together.
- Status always has a label or icon. Every async action shows pending, success and failure. Every screen has loading, first-use empty, filtered-empty and recoverable-error states. Motion explains cause and effect, respects `prefers-reduced-motion`, and autoplay has a visible pause control.
- Quiet by default: hairline borders, flat surfaces, `shadow-card` for resting surfaces and `shadow-pop` for floating layers. Type: Hanken Grotesk for UI, `font-mono` for traces and IDs.

## 3. Operating rules

- **Parallel sessions exist.** Before editing a file, check `git status` and its modification time. If it changed since you read it, re-read it and integrate. Never delete or overwrite uncommitted work you did not create; if two efforts conflict, stop and ask. Never revert, stash, reset, checkout or commit the user's uncommitted changes.
- **Verify before designing.** For every screen, list the backend capability it needs and confirm it exists in `internal/` (read the code, not the docs). If the API is missing, add it in the owning domain package with its own repository, a use case, and a migration numbered from `ls migrations` (never edit an applied file, never reserve ranges); transport in `internal/httpapi` decodes, authorizes, calls the use case and encodes, with no SQL or rules.
- **One canonical path.** When you replace a screen, route or API, delete the old one and update callers, tests and docs in the same change. No redirects, aliases, compatibility shims or parallel stores.
- **Fix root causes.** When a defect appears, also change the design so the class cannot recur (constraint, single owner, valid-by-construction fixture). Files stay near 300 lines; functions do one thing; names carry intent; typed constants instead of magic strings.
- **Frontend layering:** feature folders import only from `shared` (and session, members, saved-views). Server state in TanStack Query. Forms with React Hook Form + Zod. Cross-feature composition happens in `app/`.
- **Honesty:** never show an agent trace step the runtime did not record; never display a model's self-rated confidence as an evidence indicator (derive it from the deterministic evidence gates); never invent metrics or claim parity that has not been tested; marketing and product copy must match what ships.
- **Known pre-existing failures** (do not mask them; fix or report): `EscalationRulesSettings.tsx` lint errors and two `OverviewPage.test.tsx` failures at the time this prompt was written. Re-run the gates to see current state.

## 4. Phases

Each phase ships working software with tests and updated docs. Deliver one, report, then continue.

### Phase 1: make the agent legible and self-improving
1. **Agent trace panel.** In inbox draft review and the agent simulator, show for each AI draft: sources retrieved (with entry and publish state), tools called with outcome, the deterministic checks that ran (known-answer, escalation, evidence, policy) and why it was sent, held for review or escalated. Render from **stored** runtime evidence, never regenerated. First confirm what `internal/runtime/evidence.go` and the draft repository persist; if the trace is not stored, add persistence and a read endpoint first. Mono type, `ai` accent only for machine steps, check/stop icons with text.
2. **Ranked knowledge gaps.** Aggregate unanswered questions by normalized text and frequency, show channel and recency, one-click "Add answer" (reuse `knowledge` resolve behavior), dismiss. Surface the top gaps on Today and in the Knowledge area.
3. **Multi-turn saved simulations.** Persist scenarios (ordered customer turns, expected outcome such as answered with source X, escalated, or held), run them through the existing simulated runtime (`Simulated` mode, no side effects), show per-turn trace, and **require a passing suite before an Agent version can be published**. Evolves `agents.TestScenario`.
4. **People context.** Avatars (initials fallback), company, linked channels and visitor context (page, UTM, only with consent) in the inbox contact panel. Decide avatar sources explicitly; do not assume WhatsApp provides photos, and treat any external avatar lookup as a privacy decision to flag.

*Acceptance:* for any AI draft a teammate can see exactly what it used and why; a question the assistant could not answer appears once in a ranked list and can be fixed in one action; an Agent cannot be published with a failing simulation suite.

### Phase 2: capabilities behind the reshaped app (layout and navigation: see redesign-prompt.md)
1. **Today** replaces Home: needs reply, waiting on customer, overdue, at risk, channel health, top knowledge gaps. Setup checklist only until complete.
2. **Assistant** area replaces the five Message-handling pages: Knowledge (sources, status, freshness, usage), Behavior (agents, known answers), Safety and handoff (escalation, policy), Simulations, Usage. Policies and agents stay the backend model, shown as advanced.
3. **Channels:** one guided setup per channel (connect, test, assign handling) and a health card (last inbound, sync failures, backlog). Merge install, widget and handling routes into it.
4. **Knowledge hub:** sources, status, review date and expiry (new fields), "used in N answers" from retrieval records.
5. **AI usage ledger and monthly cap:** verify what the backend budget code enforces; build the missing ledger and a hard stop that hands off to a person; show spend and cap in the UI.
6. **Inbox cleanup:** one filter bar with saved views and active-filter chips, thread toolbar with explicit AI/human state, relative times, compact status/priority/assignee.
7. **People:** one person across channels with merge; Leads becomes a saved view unless the owner decides otherwise.

*Acceptance:* a new user connects a channel, adds knowledge and sees a simulated reply within minutes without learning "policy" or "agent" vocabulary. Navigation matches `rebuild-brief.md` §3 and no replaced route remains.

### Phase 3: table-stakes gaps
Mentions and collaborators in notes; snooze and reopen rules; assignment rules (round-robin or load) and business hours; CSAT after resolution; typed contact fields, lifecycle events and segments; URL and file knowledge import with resync and status (guard against SSRF, redirects, partial indexing); escalation-rule editing with one update API and revision/conflict handling; audit log view; persistent website visitor resume with a defined credential lifecycle.

### Phase 4: out of scope here
The public site is already rebuilt. Copilot, HubSpot sync, more channels, proactive triggers, help center and broadcasts (needs consent, opt-out and service-window safeguards first) wait for pilot evidence.

## 5. Gates for every phase

Run and report results verbatim, including failures you did not cause:

```sh
cd apps/web && npm run typecheck && npm run lint && npm run test && npm run build
make vet && make test        # Go; make test-integration needs a disposable *_test database
```

Also: tests for loading, empty, filtered-empty and error states; keyboard and screen-reader semantics for new interactive components; screenshots at 390, 768 and 1280px in light and dark, checked for horizontal overflow; `theme.test.ts` still passing.

## 6. Report format

At the end of each phase: what shipped (user-visible), what was deleted, migrations added, gates run with results, anything not verified (live providers, customer validation, cross-browser, screen readers), and the decisions you need from the owner. Do not claim a phase is done if a gate failed.

## 7. Start

Begin with **Phase 1, item 1** (agent trace). Before writing UI, report what the runtime currently persists and the API you propose.
