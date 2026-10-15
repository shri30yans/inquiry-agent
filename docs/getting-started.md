# Run the Inquiry platform

## Local prerequisites

- Go 1.26+
- Node.js 24+ (frontend build and dev server)
- PostgreSQL 17 with `citext` available (the migrations install it)
- A 32 byte base64 encryption key for provider credentials

Copy `.env.example` to `.env`, set `DATABASE_URL`, `SUPABASE_URL`, `SUPABASE_ANON_KEY` and `APP_ENCRYPTION_KEY` (`openssl rand -base64 32`). Configure the Supabase project to use an asymmetric ES256 or RS256 signing key; the API discovers the public key from JWKS and verifies access tokens locally. For a local Supabase project still using legacy HS256, set `SUPABASE_JWT_SECRET` from the local Auth configuration. The API rejects that legacy secret in staging and production. Apply the schema with `make migrate-up`.

Create a Supabase project and enable email/password sign-in. Add each local and deployed app origin to Supabase Auth's redirect allowlist with a `/**` path pattern. Confirmation redirects use `/app/login` for account sign-in and `/app/join?invite=…` for invited teammates; password recovery returns to `/app/reset-password`. Configure the reset email template to preserve the recovery type and redirect to that route. The browser and API use the project URL and public anon key; neither needs the service-role key.

After moving from app-owned passwords to Supabase Auth, existing users who do not already have a Supabase identity must register with the same email and confirm it. Users whose provider identity already exists should sign in or reset their password. Inquiry links that verified identity to the existing profile and restores its account access; old app passwords and sessions are removed.

## Development

Run the API (`make run-api`) and the worker (`make run-worker`), then `make web-dev`. Vite serves the site and application with hot reload and proxies `/api` to `INQUIRY_API_ORIGIN` (default `http://localhost:8080`). Open the Vite URL and choose **Create an account**. Confirm a new email when required, then sign in. Existing users should choose **Sign in**. The application resolves the existing account automatically and opens `/app`; it never asks you to create a workspace.

To run everything from the API process instead, `make web-build` and open `APP_HTTP_ADDR`: `/` is the public site and `/app/` the application. In production the API refuses to start without a frontend build at `WEB_DIST_DIR`.

## Connect channels

Open **Settings → Channels**.

- **Email:** link the inbox (IMAP) and outbox (SMTP) as separate steps using your provider's server details. A mailbox works when the provider enables standard mail access; many require an app password when two-step verification is on. There are no native Gmail or Microsoft integrations. See [the email connection guide](email-flow.md).
- **WhatsApp:** enter the phone number ID, WABA ID and access token. Set `WHATSAPP_APP_SECRET` and `WHATSAPP_WEBHOOK_VERIFY_TOKEN`, expose `/webhooks/whatsapp` over HTTPS and subscribe the app to the `messages` field. In **Settings → Saved replies → WhatsApp**, add templates that Meta has already approved. Editing a local reference in Inquiry does not submit it to Meta.

- **Website:** create a channel with exact allowed website origins, then integrate the visitor session and message endpoints in your own website UI. No hosted widget is installed. See [the public website API guide](website-api.md).

## Invite your team

Owners open **Settings → Team → Invite teammate**, choose a role and share the one-time link. It expires after seven days.

Account confirmation and password recovery emails are sent by Supabase Auth. Account invitation links are currently shared manually by account owners. Product email delivery is configured separately from linked customer mailboxes: development defaults to a console sink, which prints rendered messages to the worker terminal. Set `TRANSACTIONAL_EMAIL_PROVIDER=ses` with `TRANSACTIONAL_EMAIL_SES_REGION`, or choose `smtp` and configure `TRANSACTIONAL_EMAIL_SMTP_*`. SMTP requires `implicit` TLS (normally port 465) or `starttls` (normally port 587). SES uses the AWS SDK credential chain. To process bounces and complaints, configure an SES event destination to an SNS topic and set `TRANSACTIONAL_EMAIL_SES_SNS_TOPIC_ARN`; the signed HTTPS endpoint is `/webhooks/email/ses` and confirms its SNS subscription. The encrypted outbox is ready for product notifications and other transactional flows.

## Turn on reply drafts

Set `OPENAI_API_KEY` (and optionally `OPENAI_MODEL`), restart the worker, and publish approved knowledge. In **Settings → Reply assistant**, choose a mode independently for Email, WhatsApp and Website: **Off**, **Draft replies for review**, or **Send safe replies automatically**. Draft-only is the safer starting point. Safe-auto is opt-in: short answers must exactly match a cited published knowledge item, and clarification must ask for one identified missing detail. When staff input is needed, the conversation is escalated; the configured handoff is sent when the channel allows it. WhatsApp free-form replies are limited to 24 hours after the customer's last message.

## Checks before deploying

```sh
make vet test            # Go static analysis and unit tests
make test-integration    # against TEST_DATABASE_URL
make web-check           # frontend typecheck, lint, tests
make build               # frontend build plus API and worker binaries
```

Apply migrations before starting the API. Keep `.env` out of source control.
