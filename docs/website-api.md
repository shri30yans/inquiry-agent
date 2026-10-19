# Website messaging API

The Website channel serves a hosted widget and a visitor API. Create a channel in the app, configure exact allowed origins, and copy the embed snippet from **Channels → Install**. The app also exposes **Appearance** settings and installation diagnostics. The widget JavaScript/CSS are served by the API.

## Visitor API

Base path: `/public/v1/websites/{channelID}`. Every request requires an allowed exact `Origin`; visitor operations do not use staff credentials or cookies. The server derives workspace, channel, visitor and conversation scope from the channel ID and bearer token. Do not send a customer, organization or conversation ID as authority.

| Method and path | Auth | Behavior |
| --- | --- | --- |
| `GET /config` | Origin | Public widget presentation and contact-capture settings; no-store response |
| `POST /sessions` | Origin | `{}` creates a visitor conversation; `{"token":"…"}` resumes it |
| `POST /messages` | Origin and visitor bearer | `{client_request_id, body}` creates inbound message; same ID and normalized body replays it |
| `GET /messages?limit=50&before=…` | Origin and visitor bearer | Chronological visitor-visible page; limit 1–100, default 50 |
| `POST /contact-request` | Origin and visitor bearer | Answer requested fields or skip; capture state is idempotent |
| `POST /email-conversation` | Origin and visitor bearer | `{"email":"visitor@example.com"}` self-reports the email, records consent and queues one transcript email; invalid email returns `422` with `field_errors.email` |
| `POST /identity` | Origin and visitor bearer | Verify host-signed identity claim and link the visitor conversation to a contact |
| `DELETE /session` | Origin and visitor bearer | Revoke visitor credential |
| `OPTIONS` | Origin | CORS preflight for supported route/method/header combinations |

JSON routes require `Content-Type: application/json`; unknown JSON fields are rejected. Visitor messages are UTF-8, nonblank, at most 16 KiB and 20,000 runes. `client_request_id` is a UUID generated once for each logical message. Reuse with changed normalized content returns conflict. Message paging uses a stable time/ID cursor. Pages exclude drafts, internal notes and queued, uncertain or failed sends.

## Credentials and capture

A session token is random and persisted only as a SHA-256 hash scoped to the website origin and conversation. Access lasts 180 days. Resume before expiry returns the current token without extending it. The stored visitor hash lets that same token resume the conversation after expiry and receive a new token with a new 180-day access period. Revoking the visitor invalidates access and resume. The hosted widget keeps its token in first-party local storage; `inquiryWidget('reset')` revokes it and clears local state.

Channel settings accept `contact_capture: "when_needed"` (default) or `"before_chat"`. `before_chat` requires one to three unique `email`, `phone`, or `name` fields with labels and required flags; at least one must be email or phone. The visitor can answer or skip the request before posting a message. `when_needed` asks for fields when a human handoff needs contact details. Self-reported data is not verified identity.

The widget offers **Email me this conversation** as a separate optional action. It asks only for an email, and is hidden for an identity with a host-verified email or after consent has been recorded. A valid submission is stored as a self-reported contact email; `visitor_email_optin_at` and the consented address are recorded on that website conversation. The encrypted transactional email contains only inbound visitor messages and published outbound replies. It excludes contact-request cards, drafts, private notes and system messages. A repeated submission for the same conversation and address reuses the same outbox intent. Invalid input changes neither contact nor consent state.

For `/identity`, generate a per-channel HMAC secret in **Channels → Install → Identity verification** and keep it server-side. Sign the exact base64url-encoded JSON claim with HMAC-SHA256; include `external_id`, optional `email`/`name`, and `expires_at` no more than five minutes ahead. Send `{claim, signature}` with visitor bearer authentication. A valid assertion links the current conversation to a contact with `verified_by_site` provenance. Rotating the channel secret invalidates previous signatures.

## Limits and response visibility

The API applies 120 requests/minute per immediate peer IP and channel; session creation is limited to 10/minute per peer IP and channel; message posts are limited to 30/minute per peer IP and visitor-token hash. Each channel is capped at 10,000 unexpired access sessions, enforced in a database transaction. Message request idempotency records are retained after access sessions expire. Bodies over the JSON request limit receive 413. Rate limits are process-local, use immediate peer IP, and do not read forwarded IP headers.

Website outbound messages are published through the shared reply reservation. `submitted` means available to visitor polling; it does not mean fetched or read. Poll while the widget is open; there is no websocket or visitor webhook subscription. The widget polls every five seconds while open/visible.

After opt-in, a published website reply is also queued by the transactional email outbox when the visitor's last widget activity is older than five minutes. Message polling, posting and session resume update that activity timestamp. The email asks the visitor to open the original website to continue; it does not include a direct link because the channel stores an allowed origin rather than a page URL or widget return route. Email suppression and bounce/complaint processing use the existing transactional email rules and retries are bounded by the outbox. Staff can read the transcript email receipt at `GET /api/conversations/{id}/website-email?org=…`; it reports `queued`, `sent` or `failed` from the outbox.

Staff can revoke a visitor through `DELETE /api/conversations/{conversation-id}/website-visitor?org={workspace-id}`. `GET /api/channels/{id}/website-diagnostics?org=…` reports last successful origin/time and origin rejection count to authorized channel managers.

For the hosted widget, channel setup and installation see [Website widget](architecture/website-widget.md). Conversation consent is introduced by migration `0034_website_email_optin.sql`; address constraints are in `0037_website_email_optin_address_constraint.sql`.
