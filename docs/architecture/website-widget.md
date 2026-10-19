# Website widget

The Website channel uses the same conversation, handling, contact and delivery model as other channels. Its public API is mounted under `/public/v1/websites/{channelID}`; the hosted assets are served from `/public/widget/v1.js` and `/public/widget/v1.css`.

## Visitor credentials and identity

A new visitor session creates an anonymous website conversation and returns a random token. PostgreSQL stores its SHA-256 hash, scoped to the website channel, exact origin and conversation. Access expires after 180 days. The stored visitor hash also permits resuming the same visitor after that access session expires; that resume rotates to a fresh token and expiry. A successful resume before expiry returns the existing token without extending expiry. The hosted widget stores the token in first-party local storage. `inquiryWidget('reset')` revokes the server-side visitor credential and clears local state. Staff can also revoke visitor access for a conversation.

A host may configure a per-channel HMAC secret and sign a short-lived identity claim on its server. The claim is base64url JSON signed with HMAC-SHA256 over the encoded claim; it includes an external ID, optional email/name and an expiry no more than five minutes ahead. `/identity` checks the signature and associates the current visitor conversation with a contact. The secret must remain server-side. Self-reported contact fields do not verify identity.

## Contact capture

The channel setting is `when_needed` by default or `before_chat`. `when_needed` requests configured missing contact information when the conversation needs an unassigned human handoff. `before_chat` requests one to three distinct email/phone/name fields before the first visitor message; at least one configured field is email or phone. The request may be answered or skipped, and the stored request state prevents repeat prompts. Agent qualification-field requests can also ask the website visitor for fields defined by the active Agent. Captured values are self-reported and validated before being stored.

The separate **Email me this conversation** action is always skippable and is hidden when a host-verified email is already known or consent was already recorded. `POST /email-conversation` validates and saves the email through `contacts`, then commits the conversation consent timestamp/address with one encrypted transactional outbox intent. Transcript selection is limited to `kind='message'`: inbound visitor text and published website replies only. Private notes, drafts, system/contact-request messages and staff-only columns are outside that query. The outbox key is stable per conversation and normalized recipient, so retries cannot create a second transcript.

`delivery.ReplyCoordinator` calls the small website publication hook in its transaction. The hook checks the conversation's recorded consent and the visitor's `last_seen_at`; the fixed live-session window is five minutes. Website polling, posting and resume refresh that timestamp. Only replies published outside that window are queued. A suppressed recipient does not block local widget publication. The email contains the reply and says to reopen the website where the chat started. It intentionally has no deep link: the saved site origin does not identify the page containing the widget or a return route. Existing suppression, bounce/complaint processing and bounded transactional outbox retries apply.

Inbox staff can inspect the transcript outbox state through the website email receipt endpoint. The thread displays `queued`, `sent` or `failed`; state is read from the outbox record rather than copied to conversation storage.

## Installation and diagnostics

Create a Website channel, configure exact allowed origins and widget appearance, then use its Install page to copy the hosted embed snippet or inspect the API contract. The browser must allow the Inquiry host in its CSP. Requests require a matching `Origin`; local HTTP origins are allowed only in development mode. The widget polls while open and visible; there is no streaming endpoint.

Channel diagnostics show the last successful origin and time plus origin mismatch count. The website management API exposes these diagnostics to authorized staff. The UI does not establish that the visitor fetched or read a reply; website replies become visible to polling when their local delivery state is submitted.

See [website-api.md](../website-api.md) for routes, request shapes, limits and custom-client examples. The visitor session lifetime, resume rotation, and capture behavior described here follow `internal/website` and its migrations.
