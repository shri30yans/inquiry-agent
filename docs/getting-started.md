# Getting started

## Prerequisites

- Go 1.26
- Node.js 24
- PostgreSQL accessible through `DATABASE_URL`

The API and worker require `APP_ENCRYPTION_KEY` outside development mode. Generate a 32-byte base64 value with `openssl rand -base64 32` for local configuration. Workspace authentication uses Supabase Auth; set `SUPABASE_URL` and `SUPABASE_ANON_KEY` in `.env`. `SUPABASE_JWT_SECRET` is only for local projects using legacy HS256 signing.

## Configure and run

```sh
cp .env.example .env
# Edit .env: set DATABASE_URL, Supabase values and APP_ENCRYPTION_KEY.
make migrate-up
make web-deps
make run-api
```

In a second terminal run `make run-worker`. In a third terminal run `make web-dev`. Vite serves the frontend and proxies `/api` to `http://localhost:8080` by default. The API address is `APP_HTTP_ADDR` (default `:8080`). Sign in or create an account through the app; workspace access is associated with the signed-in account.

To serve the built frontend from the API instead, run `make web-build` and start `make run-api`. The API serves the public site at `/` and the application at `/app/`. `WEB_DIST_DIR` defaults to `apps/web/dist`; in non-development mode the API requires a valid build there.

## Channels and background work

- **Email:** link the inbound IMAP and outbound SMTP settings on a channel account. The worker polls active email channels according to `EMAIL_POLL_INTERVAL_SECONDS`. See [email flow](email-flow.md).
- **WhatsApp:** configure the channel and `WHATSAPP_APP_SECRET` plus `WHATSAPP_WEBHOOK_VERIFY_TOKEN`; expose `/webhooks/whatsapp` to the provider. Incoming messages and delivery status events are push-driven to the API.
- **Website:** create a Website channel, configure allowed origins, and use **Install** for the widget or custom API. See [website messaging](website-api.md).

The worker also processes message rules, pending Agent suggestions, automatic replies, escalation and delivery sweeps. `OPENAI_API_KEY` enables the configured OpenAI-compatible model path; without it, AI suggestion services are not constructed. Fixed known-answer handling does not require a model.

## Local checks

```sh
make vet
make test
```

For database integration tests, set `TEST_DATABASE_URL` to a fresh local database whose name ends in `_test`, then run `make test-integration`. For frontend checks use `make web-check`; for a production frontend build use `make web-build`. See [verification](testing/verification.md) for the browser fixture review and observed verification record.
