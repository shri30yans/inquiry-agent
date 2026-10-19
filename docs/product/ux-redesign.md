# Inquiry UX redesign

This is the product-facing UX blueprint for improving Inquiry's public site and signed-in app. It turns the attached design board into a usable design direction while keeping route, policy, and data contracts in `information-architecture.md`, `product-design.md`, and the repository guidance canonical.

The attached **Inquiry — UI, design language and UX** HTML is a static visual reference. Use its Hanken Grotesk app font, Bricolage Grotesque display font, restrained surfaces, and distinct treatments for human replies, AI drafts, private notes, and system activity. Its mockup URLs and sample actions are not product contracts.

## Research translated into decisions

- Nielsen Norman Group's homepage guidance says visitors should understand who the company is and what it does, see a concrete example, and have clear next actions. The home page now names website AI support and approved knowledge in the first viewport, then shows a sample conversation and a direct signup action.
- NN/g's usability heuristics emphasize visible system status, language that matches the user's task, and recognition instead of recall. Apply this to setup progress, message authorship, agent publication state, escalation ownership/deadlines, and active inbox filters.
- NN/g distinguishes filters as controls that narrow a known result set from more complex faceted navigation. Inquiry's inbox should stay a compact set of task-relevant filters, with the current scope and active refinements visible.
- The app's canonical URL state is the source for shareable inbox views. Search uses `q`; status, channel, assignee, unread, tag, priority, and sort each have one canonical key. Search and tag typing replace the current history entry, while deliberate filter choices can remain navigable history steps.

Sources:

- [Homepage Design: 5 Fundamental Principles — Nielsen Norman Group](https://www.nngroup.com/articles/homepage-design-principles/)
- [10 Usability Heuristics for User Interface Design — Nielsen Norman Group](https://www.nngroup.com/articles/ten-usability-heuristics/)
- [Filters vs. Facets: Definitions — Nielsen Norman Group](https://www.nngroup.com/articles/filters-vs-facets/)

## Public website

### Landing page

> Superseded: the public site is rebuilt around omnichannel handling (WhatsApp, email and website) and the "what Inquiry did" explainer. See `apps/web/src/landing` and [rebuild-brief.md](rebuild-brief.md). The website-only hero description below is historical and should be removed when this document is next revised.

**First screen:** brand at upper left; Product, Pricing, and Docs as primary navigation; Sign in as a quiet secondary action; Get started as the only filled action. On narrow screens, collapse the links into a keyboard-accessible menu and keep Get started visible.

The hero should answer, in order:

1. What is it? Website AI support.
2. Why trust it? Answers come from knowledge the team approves.
3. What if AI is not enough? A teammate can take over with the conversation context.
4. What can I do now? Create an account or see the product flow.

Show a real product-shaped example in the first viewport: visitor question, answer, source citation, and handoff. The next sections explain the workflow, shared inbox, and safety controls. Avoid generic AI claims, unsupported channel coverage, or decorative metrics that the product cannot substantiate.

### Pricing and product pages

Pricing must state plainly when plans are not published. A CTA must lead to the thing its label promises; account creation is labeled as account creation, not a sales conversation. Product pages should each explain one capability, its relationship to the shared inbox, and the next setup step.

## Signed-in app navigation

Keep one persistent account shell. The primary rail follows the work: **Today, Inbox, People, Assistant, Channels, Insights**, with Settings at the bottom. Keep the rail icon-first by default and let each teammate pin it open. Leads is a view under People. Rules, reply behavior, escalation settings, agents, knowledge and reusable replies are sections under Assistant. Keep workspace identity in the top bar; show a workspace switcher only when the session has multiple memberships. Put command/search, availability, notifications, appearance and sign-out in the top bar and account menu. Page headings own their titles, and the shell provides a skip-to-content link.

On mobile, keep Today, Inbox and People in a bottom tab bar. More opens the remaining destinations. Keep the active destination clear on nested routes and use the same section-navigation pattern across areas.

## Screen-by-screen UX

| Screen | Main job | Primary placement and behavior |
| --- | --- | --- |
| Sign in | Return to the workspace | Email and password first; full-width Sign in; password recovery directly below; signup as the secondary link. Keep provider connection credentials out of this form. |
| Create account | Start a workspace | Name, work email, password, then one Create account action. If confirmation is required, replace the form with an explicit confirmation state and offer resend/change email. |
| Invitation | Join an existing workspace | Show inviter/workspace context before accepting. Keep accept/join primary; explain expired or invalid links with one recovery action. |
| Password recovery | Regain access | Ask for the account email; show a neutral confirmation that does not reveal whether an address exists. Reset form validates the new password and then returns to sign-in. |
| Home | Decide what needs attention today | Put setup progress first only while setup is incomplete. Then show urgent/overdue conversations, broken channel or AI configuration, and pending drafts. Every row links to the exact item and has one clear next action. Keep trend metrics secondary to work that can be done now. |
| Inbox | Resolve conversations with context | Keep status queues and search at the top of the list; filters and saved views next; conversation list beneath. Selecting a thread opens the reply area and customer context. Put assignment, status, priority, and escalation actions in the thread toolbar; keep sending visibly separate from private notes and AI draft review. |
| Conversation | Read and act safely | Visually distinguish visitor, teammate, AI draft, private note, escalation, and delivery/system events. Draft actions say whether they insert, approve, send, or reject. Never make a draft appear sent before delivery succeeds. |
| People / Leads | Track people and qualification | Keep the people list and leads view under one People destination. A profile opens in a contextual detail view. Keep contact actions near identity and qualification details, with stage and owner easy to update. Filters should be visible and resettable. |
| Channels | Connect a customer entry point | Show connection state and the next required step. A website channel progresses through install, appearance, and handling assignment. Email and WhatsApp show provider-specific connection state and recovery guidance. |
| Assistant | Explain and control what happens to an inbound message | Make Rules, Reply behavior, Escalations, Agents, Knowledge and Replies directly discoverable as sections. Use one ordered preview: matching escalation rule, known answer, optional single Agent, then the policy's human/alert outcome. Show channel assignments and live/published version. Make every step inspectable. |
| AI Agents | Create and control reusable AI behavior | Agent list shows draft/published state and which policies use each Agent. Create/edit covers identity, guidance, safety, and tools; a test panel previews behavior against approved knowledge. Review changes, publish a version, then choose it in a response policy. Show use count and affected policies before changes. |
| Escalation rules | Ensure the right work reaches a person on time | Rule editor names the matching phrase/condition, owner or assignment behavior, response deadline, and alert behavior. The rule must also be selected in a response policy; the policy then connects it to channels. Show this relationship inline so a saved rule is not mistaken for an active one. |
| Needs attention queue | Work urgent human handoffs | Sort by urgency and deadline, then age. Each row shows why it escalated, owner, time remaining/overdue, channel, and a direct open action. Empty state links to escalation setup only when there are no live items. |
| Insights | Understand outcomes and trends | Start with a date range and a few decision-oriented metrics; show definitions and denominators. Each chart supports a relevant drill-down to conversations or channels. Keep loading, empty, and partial-data states distinct. |
| Team / Replies | Manage workspace operations and reusable wording | Team settings focuses on roles and invitations. Replies live under Assistant and separate email replies from approved WhatsApp templates, showing where each can be used. Keep destructive actions away from routine actions. |

## Inbox filters and search

Use status as the primary queue selector: All, Open, Awaiting approval, Needs attention, Waiting, Resolved, and Archived. Keep Needs attention aligned with the escalation queue route so the two destinations have distinct purposes: a status filter for conversations and a work queue for actionable escalations.

Keep the common path light: search, saved views, quick My conversations and Unassigned filters, then status tabs. Place channel, assignee, priority, tag, unread, and sort under one Filters control. Show an active-filter count even when the panel is collapsed and a visible Clear all action when any filter or search is active. Render selected values as removable chips; each chip removes only its own refinement. Preserve status and refinements in the URL and saved views using the canonical contract in `features/inbox/filters.ts`.

Search behavior:

- Search across the server-supported conversation fields with a short debounce so each keystroke does not issue a request.
- Preserve the query while opening a conversation and returning to the list.
- Keep the input value, URL, and result set in sync; replacing history while typing prevents the Back button from replaying every character.
- Show a result count when available, loading feedback without clearing prior rows, and a no-results state with a single clear/reset action.
- Do not create a second in-memory filter model or compatibility URL keys.

## Agent setup and control flow

```mermaid
flowchart LR
  A[Connect a channel] --> B[Create approved knowledge and fixed answers]
  B --> C{Need AI for unmatched questions?}
  C -- No --> D[Use a human response policy]
  C -- Yes --> E[Create and test one Agent]
  E --> F[Review and publish Agent version]
  F --> G[Select Agent in a response policy]
  D --> H[Select policy for channel]
  G --> H
  H --> I[Send a test message]
  I --> J[Activate and monitor]
```

The Agent owns AI identity, guidance, safety, and tools. The Handling policy owns whether replies are human-only, drafts for approval, or eligible for automatic sending; known answers; escalation selection; and handoff behavior. The channel owns provider connection details and selects one policy. A policy may be shared by multiple channels. Never imply that creating an Agent alone activates it.

In the Agent editor, use a guided sequence: **Purpose → Instructions → Safety & tools → Test → Publish**. Keep a persistent draft/published status and a version history. Testing must show the input, proposed reply, knowledge sources, and why a response would hand off or be withheld. Publishing is explicit; users can see which policies/channels will be affected before publishing a new version.

Current contract gap: the Agent API persists name, instructions, and safety rules, while runtime tool availability is currently assigned by the server. The UX can explain available tools, but editable tool switches need a single explicit Agent API/version contract before implementation.

## Escalation setup and operation

Setup flow: create a rule with a clear match and response owner/deadline → select it in a response policy → assign that policy to one or more channels → send a matching test message → confirm the resulting conversation in Needs attention. The rule editor should show **Enabled in N policies / M channels** and link to those policies. If it is not selected by any assigned policy, label it inactive for routing.

Current contract gap: the rule UI supports creation and deletion but not editing. Keep the editing path in the redesign, but add it only with one canonical update API and revision/conflict behavior; do not simulate edits by deleting and recreating a rule, since policies refer to rule identity.

Operational flow: escalation appears in Needs attention with reason and SLA → an owner accepts or reassigns it → teammate replies or changes state → the queue reflects completion. Keep automatic assignment, manual ownership, and notifications explicit; do not let “escalate” silently resolve or send a reply.

## Visual and interaction system

- Use Hanken Grotesk for dense product UI, Bricolage Grotesque for marketing/display headings, and monospace for agent traces.
- Prefer semantic theme tokens, clear type hierarchy, consistent spacing, and hairline dividers. Use cards to group a task, not as a border around every control.
- Follow [the design system](design-system.md): ink for people and primary action, the single `ai` accent for machine-authored content, reserved state colors for status, and a distinct private-note treatment. Pair color with labels and icons.
- Every asynchronous action exposes pending, success, and failure. Keep the user's entered values after an error. Use inline field errors; reserve toast messages for completed actions that do not need further attention.
- Every screen has a useful loading state, first-use empty state, filtered empty state, and recoverable error state. Keep keyboard focus visible and controls labeled; support keyboard operation and reduced motion.
- On narrow screens, place the main action where it remains reachable, collapse secondary filters, and keep conversation details in a sheet. Avoid horizontal page overflow.

## Delivery order

1. Lock the product promise, public navigation, and truthful signup/pricing language.
2. Simplify Inbox filters and make Awaiting approval visible; verify search, URL, saved-view, and reset behavior together.
3. Refine Home around next actions and setup completion.
4. Make Agent publishing/control and escalation activation/ownership relationships visible.
5. Apply the shared typography, semantic colors, spacing, message authorship, and responsive states across remaining screens.
