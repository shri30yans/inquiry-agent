# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Users
Small service teams (owner-operators and small staffs) who field customer inquiries over email, WhatsApp and a website widget. No vertical is locked in; real-estate agencies and consultancies were considered and not chosen. Teammates share one inbox and need to answer quickly without dropping anything.

## Product Purpose
Inquiry removes the cost of answering repetitive customer inquiries by hand. AI Agents reply on the team's behalf, so the team saves time, customers get responses 24/7, and customers end up happier. A shared inbox makes sure no reply is ever missed, and work can be delegated to people. Success is inquiries answered correctly and promptly, with a person stepping in only when needed.

## Positioning
Lead with the problem solved, then the mechanism. Confirmed claims, in this order of emphasis:
- AI Agents that reply: save time, answer 24/7, leave customers happier.
- Shared inbox: never miss a reply, delegate to teammates.
- Testable Agents: run tests in the UI to see how an Agent behaves before relying on it.
- Deterministic parsing and known answers: a known-answer match runs before any AI, and exactly one handling path is resolved per inbound message.
- Value for money (pricing numbers are an open business decision).
- Delegation to people when needed: unmatched or unsafe messages go to a human.

## Operating Context
Teams work in a web app at `/app/*` (Today, Inbox, People, Assistant, Channels, Insights, Settings). The public site lives at `/`. Channels are email (IMAP in, SMTP out), WhatsApp Cloud API, and an origin-scoped website widget. Handling is a reusable account-owned policy shared by channels; an optional Agent supplies AI identity, guidance, safety and tools.

## Capabilities and Constraints
- Shipped code paths: email and WhatsApp channels, website messaging, shared conversations and contacts, handling policies, known answers, Agent drafts and runtime, message rules, leads, knowledge, analytics, delivery tracking.
- Not built: general workflow runtime beyond message rules, knowledge URL import.
- Team joining uses single-use invite links; there is no email invitation or email verification flow.
- Copy must stay honest to shipped capability. Live provider behavior (WhatsApp, email, LLM) has not been verified.
- Pricing is undecided.
- Engineering constraint from AGENTS.md: shadcn/ui is the only component system and semantic theme tokens only.

## Brand Commitments
The user wants a clean, high-professional design language with smarter components, not playful. Binding references (2026-10-17): the product-led, interactive AI demos of Intercom Fin and Linear; the "Sorting Office" idea (messages land in distinct colour bays) with clean, fully legible text; light, white ground. The user declined the dealt concept directions, so convention executed at full craft is the commitment.

## Evidence on Hand
Research in `docs/research/` (competitor analysis, customer evidence, review insights). Code-level verification only; no customer validation, load testing, screen-reader testing or cross-browser testing beyond Chrome is recorded. Do not fabricate customers, testimonials or benchmarks.

## Product Principles
- Lead with the customer problem, not the feature.
- Delegation with accountability: AI handles what it safely can, people handle the rest, and every outcome is recorded.
- Make Agent behavior inspectable and testable before it goes live.
- Never claim more than the shipped code does.
- One handling path per message: deterministic first, optional AI second, human otherwise.
