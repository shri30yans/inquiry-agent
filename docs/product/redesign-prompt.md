# Redesign prompt: end-to-end UX, navigation and content editing

Paste everything below the line into a fresh agent session. It redesigns the signed-in experience: shell and navbar, information architecture, the way authored content (saved replies and WhatsApp templates first) is edited, and the screens that sit on them. New *capabilities* (agent trace, gaps, simulations, usage cap, source import) are in [prompt.md](prompt.md); this prompt supplies the shell, navigation and editor pattern those features land in. Reasoning and the parity matrix are in [rebuild-brief.md](rebuild-brief.md).

**Order:** run this prompt's Phases R1 and R2 first. Where `prompt.md` Phase 2 describes navigation, Today, the Assistant area, guided channel setup, People or inbox layout, this prompt supersedes it; `prompt.md` keeps ownership of the capabilities (usage ledger and cap, knowledge freshness and usage fields, source import).

---

You are redesigning Inquiry's signed-in app (`apps/web`, plus the Go domains it needs) from first principles for one goal: **a small team can see what needs them, trust what the assistant did, and change what customers are told, in as few steps as possible.** Work phase by phase, ship each phase green, and report at the end of each.

## 0. Read first, in this order

1. `AGENTS.md`: engineering standards and canonical-path rules. They override anything below.
2. `docs/product/design-system.md`: tokens, color roles, states, accessibility.
3. `docs/product/rebuild-brief.md` §2 (audit), §3 (target navigation), §4 (parity matrix).
4. `docs/product/information-architecture.md`, `docs/architecture/frontend.md`, `docs/architecture/blueprint.md`.
5. The shell and templates code listed in §1 below, and `apps/web/src/landing/` for the visual language (reference only; do not change it).

## 1. What exists today (verified in code; re-verify before relying on it)

**Navigation and shell**
- `app/shell/Sidebar.tsx`: 256px sidebar. Text-only "Inquiry" wordmark, a static workspace card (not a switcher), four labeled groups for eight items (`app/navigation.ts`), then a footer holding Settings, a **theme `<select>`**, an Available/Away **switch**, and the user row with sign-out. Too much chrome in the primary nav; settings-like controls live in it.
- `app/shell/WorkspaceLayout.tsx`: 62px header with a hand-computed breadcrumb ("Account name / Page label", first-level match only), the command palette trigger and notifications. Mobile uses a hamburger drawer.
- `app/CommandPalette.tsx`: hand-rolled `<dialog>` that filters only the nav labels and offers a link to inbox search. `shared/ui/command.tsx` (cmdk) already exists, so there are **two implementations**. No search across conversations, people, knowledge or replies, and no actions. There is **no global search endpoint** in `internal/httpapi/routes.go`.
- Three stacked navigation styles: the sidebar; `features/handling/HandlingLayout.tsx` top tabs (six sections); `app/shell/SettingsLayout.tsx` left list. `inbox/attention` and the four channel sub-routes (handling, install, widget, list) are reachable but not discoverable.

**Templates (saved replies)**
- `features/templates/*`: Settings → Saved replies renders two stacked lists, **Email replies** and **WhatsApp templates**. Create and edit happen in a **modal dialog** (`EmailReplyDialog.tsx`, `WhatsAppTemplateDialog.tsx`), far from the inbox composer where they are used.
- Email reply = `label` (≤120), `subject` (≤998), `body_text` (≤10000), plain text. **No variables, no preview, no revisions, no usage information, hard delete.** API: `/api/email-reply-templates` (read `inbox.read`, write `channel.manage`).
- WhatsApp "template" = metadata only: `provider_template_name`, `language`, `body_parameter_count`, per account. Inquiry **cannot edit approved text** and never submits to Meta; the UI cannot show the body, variables' meaning or approval status. Nothing in `internal/` lists templates from Meta.

Treat these as the starting point and the list of defects to design away.

## 2. Principles for the redesign

1. **Navigate by job, not by data model.** Eight-plus mixed destinations become six jobs plus Settings.
2. **One navigation paradigm.** A primary rail and one shared section navigation. No tabs-in-sidebar-in-page.
3. **Edit where you use it, and see what the customer sees.** Authoring has live preview, variables with samples, validation inline, and "where is this used".
4. **Never lose work, never surprise.** Unsaved-changes guard, undo for destructive actions, version history for anything customer-facing.
5. **Make state and risk visible.** Channel health, AI vs human ownership, overdue work and unpublished changes are visible from every screen, in the navigation.
6. **Plain language.** "Replies", "How we reply", "Assistant". Not "policy", "agent version" or "template" in primary UI unless the term is the provider's (WhatsApp template).
7. **Quiet visual language**: humans are ink, machines are color ([design system](design-system.md)). Semantic tokens only.

## 3. Navigation redesign (Phase R1)

**Primary rail** (shadcn `sidebar` primitive with `collapsible="icon"`): 56px icon rail by default, user-pinnable to 232px with labels (persist the preference client-side only). Tooltips with labels and keyboard hint when collapsed. Items, in order:

| Item | Route (proposed canonical) | Live signal in the nav |
| --- | --- | --- |
| Today | `/app` | none |
| Inbox | `/app/inbox` | count of needs-attention + overdue; `attention` queue is a view inside Inbox, not a hidden route |
| People | `/app/people` | none (People and Leads are section views at `/app/people` and `/app/people/leads`) |
| Assistant | `/app/assistant/…` | dot if an agent change is unpublished or knowledge needs review |
| Channels | `/app/channels` | dot if any channel is unhealthy |
| Insights | `/app/insights` | none |
| Settings (bottom) | `/app/settings/…` | none |

Routes are proposals; change them only with a written rationale. Per AGENTS.md there are **no legacy routes, redirects or aliases**: replace `/app/contacts`, `/app/pipeline`, `/app/handling/*`, `/app/analytics` and update every caller, test and doc in the same change, including `docs/product/information-architecture.md`.

Signals are data, not decoration. Before adding a count or status dot, identify its tenant-scoped query, freshness, error state and destination. Omit the signal when that data is unavailable; never infer channel health or assistant changes from unrelated records. Keep the primary rail ungrouped and ordered Today, Inbox, People, Assistant, Channels, Insights; put Settings at the bottom. Assistant section navigation contains Rules, Reply behavior, Escalations, Agents, Knowledge and Replies. Leads stays a view inside People.

**Top bar** (slim, one row):
- Left: **workspace menu** showing account name and role. Offer switching only if the session model supports more than one membership (verify via `/api/me`); otherwise it is a read-only label with account settings.
- Center: **global search and command** control (`⌘K`, also `/`), the primary way to jump anywhere.
- Right: **Availability pill** (Available/Away; keep the existing presence semantics: heartbeat every 60s, unavailable after two minutes), notifications, and an **avatar menu** containing profile, theme (System/Light/Dark as a segmented control), keyboard shortcuts and sign out.
- Remove the theme `<select>`, the Availability switch and the sign-out button from the rail footer, and remove the hand-computed breadcrumb. Pages own their title; breadcrumbs appear only on nested detail pages.

**Section navigation:** one shared component rendered as a left column on wide screens and horizontally scrolling tabs on narrow ones, driven by a single typed config per area (Assistant, Channels, Settings, Insights if needed). It replaces `HandlingLayout`'s tabs and `SettingsLayout`'s list. Each item can carry a status badge.

**Command palette:** rebuild on `shared/ui/command` (cmdk) and delete the hand-rolled dialog. Groups: Jump to (pages and sections), Actions ("New reply", "New knowledge entry", "Set status Away", "Open attention queue"), then conversations and people. Federated search needs a backend contract: first confirm what exists; if you add one endpoint (e.g. a single bounded `GET /api/search`), put it in a domain package with tenant scoping and tests, not in transport. If it is not built in R1, ship pages and actions plus a clear "Search conversations for '…'" row that uses the existing inbox query, and say so in the report.

**Mobile:** bottom tab bar (Today, Inbox, People, More) with `More` opening a sheet for the rest; compact top bar. The inbox thread opens full-screen with a back affordance.

**Accessibility:** landmark structure (`banner`, `navigation` with distinct labels, `main`), skip link, `aria-current="page"`, roving focus in the rail, visible focus ring, shortcuts documented in the avatar menu and never required.

*Acceptance:* every destination is reachable from the rail or `⌘K` in at most two actions; there is exactly one command-palette implementation and one section-navigation component; no settings-type control remains in the rail; keyboard-only and 390px flows work; old shell code and routes are deleted.

## 4. Content editing redesign (Phase R2): Replies first

### 4.1 Where it lives
Rename **Saved replies** to **Replies** and move it under **Assistant → Replies** (human-sent wording, next to Known answers and Knowledge). It is also reachable from the composer and from `⌘K`. Delete the Settings → Saved replies route.

### 4.2 The authoring pattern (build once, reuse everywhere)
Create a shared authoring layout (`apps/web/src/shared/authoring/`, composed from shadcn `resizable`, `tabs`, `badge`, `button`, `alert-dialog`; no new component library) used by Replies now and by Known answers, Knowledge entries, Agent guidance and rules later:

- **Master-detail, not modal.** Left: searchable, filterable list (type, status, recently edited). Center: the editor. Right (collapsible; below on narrow screens): **live preview** and **where used**. Routes are deep-linkable (`/app/assistant/replies/:id`).
- **Header:** title, status chips (Draft / Published / Archived), last edited by and when, primary action (Save), overflow menu (Duplicate, Archive, History).
- **Safe editing:** dirty indicator, unsaved-changes guard on navigation, `⌘S` to save, inline field errors, entered values preserved after server errors, stable loading skeletons, first-use empty state with a clear first action.
- **Undo, not confirm-and-lose:** archive with an undo toast; hard delete only from Archived, with a confirmation naming the object and where it is used.
- **Version history:** every save of customer-facing wording creates a revision (author, time, diff against previous) with restore. This needs a revisions table; add it with a numbered migration, never editing an applied one.

### 4.3 Email replies
Fields stay `label`, `subject`, `body_text` with the existing limits (single source: the backend's limits; the form mirrors them with live counters). Add:
- **Variables (merge fields)** inserted from a typed picker, not free text: a small, explicit set such as contact first name, contact company, your name, workspace name. The backend owns the set, the rendering and the validation; the frontend never re-implements substitution.
- **Preview against a sample:** choose a real contact or conversation (or a built-in sample) and see the subject and body exactly as they will render, with unresolved variables flagged.
- **Where used:** conversations that used it recently (if cheaply derivable), plus any Known answer that references it. Do not invent usage numbers; omit the panel until the data exists.

### 4.4 WhatsApp templates (honest model)
These are Meta-approved and **immutable in Inquiry**. The UI must say so inline and never present an edit form for approved text.
- Show per template: provider name, language, **approved body with numbered variables**, and **approval status**. First verify whether the Cloud API adapter can read the template list; if it can, fetch and show real body and status and replace manual entry with "choose from your approved templates". If it cannot, keep metadata entry, label the body as unknown, and add the adapter capability as a clearly scoped backend task.
- **Variable mapping:** map each numbered variable to a merge field, with a preview and a hard validation that blocks sending when a variable is unresolved.
- Show the rule it exists for: templates are how you message outside the 24-hour service window. Link to "Edit in Meta" for text changes.

### 4.5 In the composer
`/` opens a picker built on `shared/ui/command` listing Replies (email) or approved templates (WhatsApp) valid for the current channel and window state. Selecting inserts the **rendered** reply, editable before sending, with unresolved variables highlighted and send disabled until resolved. "Manage replies" deep-links to the editor. Never auto-send a reply on selection.

*Acceptance:* a teammate creates an email reply with a variable, previews it against a real contact, saves, finds it with `/` in a conversation, edits the rendered text and sends, without opening a modal; restoring a previous revision works; archive is undoable; WhatsApp templates show body and status (or an explicit "not available" state) and cannot be edited; Settings → Saved replies no longer exists.

## 5. Screen redesigns (Phases R3–R5)

Use the shell, section navigation and authoring pattern. Each screen gets loading, first-use empty, filtered-empty and error states.

- **R3 Today and Inbox.**
  - *Today* replaces Home: needs reply, waiting on customer, overdue, at risk, channel health and (when the capability exists) top knowledge gaps. The setup checklist shows only until complete and becomes a guided first-run (connect a channel, add three knowledge entries, test, publish).
  - *Inbox:* one filter bar (search, saved views, active-filter chips, a single Filters popover, a visible Clear all), status as the primary queue selector, thread toolbar with explicit **AI / human state** and a prominent Resume AI, relative timestamps, compact status/priority/assignee. Remove the page subtitle and stray help button. Customer, AI draft, teammate, private note and system events are visually distinct.
- **R4 Assistant and Channels.**
  - *Assistant* sections: Knowledge, Known answers, Replies, Behavior (agents), Safety and handoff (escalation, response mode), and later Simulations and Usage. Policies and agent versions stay the backend model, shown as advanced, never the first thing a new user meets. Show the one ordered handling preview: escalation, known answer, optional single Agent, human outcome.
  - *Channels:* one guided setup per channel (connect, test, choose how replies are handled) with a health card (last inbound, sync failures, backlog). Merge the install, widget and handling routes into it.
- **R5 People, Insights, Settings.**
  - *People:* one person across channels with merge, lifecycle, tags; Leads as a saved view.
  - *Insights:* a date range, a few decision-oriented metrics with definitions and denominators, drill-down to conversations.
  - *Settings:* Team, Integrations (webhooks), Audit log, Billing as sections via the shared section navigation.

## 6. Cross-cutting UX rules

- **Language:** short, task-first labels; one term per concept; no jargon in primary UI. Error messages say what happened and what to do next.
- **States:** every async action shows pending, success and failure; keep the user's input after an error; use toasts only for completed actions that need no follow-up.
- **Motion:** functional only, `prefers-reduced-motion` honored, no autoplay in the app.
- **Responsive:** 390, 768 and 1280px; no page-level horizontal overflow; data-dense views scroll within their own region.
- **Accessibility:** WCAG AA, full keyboard operation, semantic landmarks and headings, live regions for async results, accessible names for every icon control. Verify with automated checks and a manual keyboard pass; screen-reader testing is not yet recorded, so say it was not done unless you did it.

## 7. Operating rules

- **Parallel sessions exist.** Before editing a file check `git status` and its modification time; if it changed since you read it, re-read and integrate. Never delete or overwrite uncommitted work you did not create. Never revert, stash, reset, checkout or commit the user's uncommitted changes. If two efforts conflict, stop and ask.
- **Verify before designing.** For each screen list the backend capability it needs and confirm it exists in `internal/` by reading code. Missing API: add it in the owning domain package (own repository, a use case, numbered migration from `ls migrations`); `internal/httpapi` only decodes, authorizes, calls and encodes.
- **One canonical path.** When you replace a route, screen or component, delete the old one and update callers, tests and docs in the same change. No redirects, aliases or compatibility shims.
- **Layering and quality:** feature folders import only from `shared` (and session, members, saved-views); server state in TanStack Query; forms with React Hook Form + Zod; files near 300 lines; functions do one job; typed constants over magic strings; fix root causes, not symptoms.
- **Honesty:** no invented metrics or usage numbers; no claim of parity that was not tested; UI copy must match what ships.
- **Known pre-existing failures** (fix or report, never mask): `EscalationRulesSettings.tsx` lint errors and two `OverviewPage.test.tsx` failures when this prompt was written. Re-run the gates to see current state.

## 8. Measure the UX, not just the code

Before changing anything, script these tasks on the current build and record steps and time; repeat after each phase and report the change:

1. Connect a website channel and see a test reply.
2. Find out why a channel stopped receiving mail and fix it.
3. Find a specific conversation by customer name.
4. Reply to a customer using a saved reply with their name filled in.
5. Create and edit a reply, then preview it.
6. Set yourself Away and confirm handoff behavior.
7. Review and approve an AI draft.

Target: every task is shorter or equal in steps, and tasks 4 and 5 drop to a handful of actions without a modal.

## 9. Gates for every phase

```sh
cd apps/web && npm run typecheck && npm run lint && npm run test && npm run build
make vet && make test        # Go; make test-integration needs a disposable *_test database
node apps/web/e2e/browser-review.cjs   # regenerate screenshots
```

Also: new interactive components have keyboard and role tests; screenshots at 390, 768 and 1280px in light and dark, checked for horizontal overflow; `theme.test.ts` passes. Report results verbatim, including failures you did not cause.

## 10. Report format

Per phase: what shipped (user-visible), what was deleted (routes, components), migrations added, task-script before/after, gates run with results, what was not verified (live providers, cross-browser beyond Chrome, screen readers), and decisions needed from the owner. Do not call a phase done if a gate failed.

## 11. Decisions to confirm with the owner before building

1. The session contract exposes `workspaces` and `/account/select`; show a read-only workspace label for one membership and a switcher for multiple memberships.
2. Use Assistant → Replies as the canonical home for reusable wording; expose it from the composer as a shortcut.
3. May we add a `GET /api/search` domain endpoint, and which entities does it cover first?
4. Can the WhatsApp adapter read the approved-template list and status from Meta in this release?
5. The merge-field set for replies (start small: contact first name, company, your name, workspace name).
6. Keep Leads as a view under People, not a primary-rail item.

## 12. Start

Begin with **Phase R0 and R1**: report the baseline task-script results and the exact navigation config you propose (items, routes, badges, section configs), then build the shell, rail, top bar, command palette and section navigation, and delete what they replace.
