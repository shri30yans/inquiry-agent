# Website messaging public API

The website channel exposes a text messaging API for a customer's own website UI or application. It does not install or host a chat widget. Visitor messages become normal inbox conversations, can trigger workflows and assistant drafts, and accept operator or eligible automatic replies.

## Create a channel

In **Settings → Channels → Website**, enter a name and between 1 and 20 exact allowed origins, for example `https://shop.example.com`. Save the public channel ID. The authenticated admin API equivalent is:

```http
POST /api/channels?org=<workspace-uuid>
Authorization: Bearer <staff-access-token>
Content-Type: application/json

{"channel":"website","name":"Shop inquiries","settings":{"allowed_origins":["https://shop.example.com"]}}
```

No provider credentials, email address or provider verification is needed. Origins require HTTPS, lowercase canonical spelling and no wildcard, path, trailing slash, user information, query or fragment. Local loopback HTTP is allowed only when the API runs in development mode. Use the origin spelling sent by your browser, including a non-default port when applicable.

## Visitor operations

All routes are relative to `/public/v1/websites/<channel-id>`. Every request requires an allowed `Origin` header. JSON requests require `Content-Type: application/json`; unknown JSON fields are rejected. These routes do not use staff authentication or cookies. Session bearer credentials are scoped to one origin, website channel and anonymous conversation.

| Method | Route | Request | Success |
|---|---|---|---|
| POST | `/sessions` | `{}` | 201: `{session_id, token, conversation_id, expires_at}` |
| POST | `/messages` | `{client_request_id, body}` plus visitor bearer token | 201 for a new message; 200 for an identical retry |
| GET | `/messages?limit=50&before=<cursor>` | Visitor bearer token | 200: `{messages, next_cursor?}` |
| DELETE | `/session` | Visitor bearer token | 204; token is revoked |
| OPTIONS | Any route above | Browser preflight headers | 204 for an allowed origin, method and headers |

`Authorization: Bearer <visitor-token>` is required for messages and revocation. A token lasts 24 hours and is returned only at session creation; the database stores its SHA-256 hash. Keep it out of URLs, analytics and logs. Prefer memory or session storage as appropriate for your website's threat model; any script running on the same page can access browser-held tokens. Session expiry/revocation cannot be undone by supplying the old conversation ID. Creating another session creates another anonymous conversation and contact.

Do not supply a customer, organization or conversation ID when posting. The server derives those from the token. Claimed email addresses or phone numbers do not authenticate visitors and are not used to merge their identities. Origin checking controls browser access; it is not proof of a visitor's identity and non-browser clients can send an Origin header.

### Browser example

Run this within your allowed website origin, using your own UI and an HTTPS API base URL:

```js
const endpoint = `https://api.example.com/public/v1/websites/${channelID}`;
async function request(path, options = {}) {
  const response = await fetch(endpoint + path, options);
  if (!response.ok) throw new Error(`Website API returned ${response.status}`);
  return response.status === 204 ? undefined : response.json();
}
const session = await request('/sessions', {
  method: 'POST',
  headers: {'Content-Type': 'application/json'},
  body: '{}',
});
const headers = {
  Authorization: `Bearer ${session.token}`,
  'Content-Type': 'application/json',
};
// Persist this UUID with this pending message; retries reuse the same pair.
const pending = {client_request_id: crypto.randomUUID(), body: 'Can you quote part ABC?'};
const sent = await request('/messages', {
  method: 'POST', headers, body: JSON.stringify(pending),
});
const latest = await request('/messages?limit=50', {headers});
// Render text with textContent or framework escaping, never raw HTML.
if (latest.next_cursor) {
  const older = await request(`/messages?limit=50&before=${encodeURIComponent(latest.next_cursor)}`, {headers});
}
// Explicitly end the visitor session when needed:
await request('/session', {method: 'DELETE', headers});
```

Browsers set `Origin` automatically. A server or curl client must set it explicitly. No secret staff token should appear in a public website integration.

## Message and reply behavior

Message bodies must be nonblank UTF-8 text, without NUL, at most 16 KiB before whitespace normalization. Leading/trailing whitespace is removed. `client_request_id` is a UUID generated once per message. A retry with the same session, UUID and normalized body returns the original message; changed content returns 409. Generate a new UUID for a new message.

Polling returns only visitor-visible inbound and published outbound messages. It excludes drafts, internal notes and queued/failed/uncertain outbound. Message objects contain `id`, `direction`, `body`, `state`, and `created_at`. Pages contain the latest messages in chronological order. `next_cursor` retrieves the preceding page using a stable `(timestamp, id)` boundary; prepend those older messages. Poll the first page again for new messages and deduplicate by ID. Poll moderately, for example every five seconds while visible, and stop while hidden. There is currently no streaming or webhook subscription.

Operators reply from the inbox or through the authenticated conversation reply API, using `body`, `client_request_id` and optionally `draft_id`. Website messages support text only. Publication uses the shared send coordinator and commits the reservation and published message atomically; there is no external provider request. State `submitted` means **available on the website**, and does not establish that a visitor fetched or read it. An intentional supplemental operator reply is permitted with a fresh request UUID.

For AI replies, configure `OPENAI_API_KEY`, run the worker and enable the Website mode under **Settings → Reply assistant**. Default mode is Off. Start with drafts for review. Automatic replies require the existing policy/knowledge/workflow guards; omitted conversation context forces review. Removing an allowed origin or disabling the channel prevents issued sessions from continuing on subsequent requests.

## Errors and resource limits

| Status | Meaning |
|---|---|
| 400 | Invalid origin header/channel ID, message, UUID, JSON, limit or cursor |
| 401 | Missing, invalid, expired, revoked or wrong-channel visitor credential |
| 403 | Origin denied or website/workspace inactive |
| 409 | Request UUID reused with different content |
| 413 | JSON body exceeds 32 KiB |
| 415 | JSON Content-Type required |
| 429 | Rate/session cap; observe `Retry-After` |
| 503 | Website API unavailable |

Per API process: 120 requests/minute per immediate peer IP and channel, 10 session creations/minute per peer IP and channel, and 30 message posts/minute per peer IP and token. A channel has at most 10,000 unexpired sessions, enforced transactionally across processes. Expired session and idempotency rows are removed when that channel creates a session; conversation records are retained.

Deployments behind a proxy need an explicit edge rate-limit configuration. The API deliberately uses the immediate peer address and ignores caller-supplied forwarding headers; otherwise shared proxy addresses can cause unrelated visitors to share a quota. Multi-replica deployments need distributed edge limits. These limits do not replace spam controls, retention policy, monitoring or production load testing.

Apply migration 0006 before running the updated API and worker. The public routes must reach the API: the API binary mounts `/public/`; configure reverse proxies to preserve that path. With a separate Vite development server, call the API origin directly from the website and configure that website origin on the channel.
