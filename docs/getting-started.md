# Run the Inquiry platform

## Local prerequisites

- Go 1.26+
- Node.js 24+ (frontend build and dev server)
- PostgreSQL 17 with `citext` available (the migrations install it)
- A 32 byte base64 encryption key for provider credentials

Copy `.env.example` to `.env`, set `DATABASE_URL`, `SESSION_SIGNING_KEY` (at least 32 characters) and `APP_ENCRYPTION_KEY` (`openssl rand -base64 32`). Apply the schema with `make migrate-up`.

## Development

Run the API (`make run-api`) and the worker (`make run-worker`), then `make web-dev`. Vite serves the site and application with hot reload and proxies `/api` to `INQUIRY_API_ORIGIN` (default `http://localhost:8080`). Open the Vite URL, choose **Create a workspace**, and you land in the new workspace.

To run everything from the API process instead, `make web-build` and open `APP_HTTP_ADDR`: `/` is the public site and `/app/` the application. In production the API refuses to start without a frontend build at `WEB_DIST_DIR`.

## Connect channels

Open **Settings → Channels**.

- **Email:** link the inbox (IMAP) and outbox (SMTP) as separate steps using your provider's server details. A mailbox works when the provider enables standard mail access; many require an app password when two-step verification is on. There are no native Gmail or Microsoft integrations. See [the email connection guide](email-flow.md).
- **WhatsApp:** enter the phone number ID, WABA ID and access token. Set `WHATSAPP_APP_SECRET` and `WHATSAPP_WEBHOOK_VERIFY_TOKEN`, expose `/webhooks/whatsapp` over HTTPS and subscribe the app to the `messages` field. Approved templates are entered in **Settings → WhatsApp templates**.

## Invite your team

Owners open **Settings → Team → Invite teammate**, choose a role and share the one-time link. It expires after seven days.

Product email delivery is configured separately from linked customer mailboxes. Development defaults to a console sink; it prints rendered messages to the worker terminal. Set `TRANSACTIONAL_EMAIL_PROVIDER=ses` with `TRANSACTIONAL_EMAIL_SES_REGION`, or choose `smtp` and configure `TRANSACTIONAL_EMAIL_SMTP_*`. SMTP requires `implicit` TLS (normally port 465) or `starttls` (normally port 587). SES uses the AWS SDK credential chain. To process bounces and complaints, configure an SES event destination to an SNS topic and set `TRANSACTIONAL_EMAIL_SES_SNS_TOPIC_ARN`; the signed HTTPS endpoint is `/webhooks/email/ses` and confirms its SNS subscription. The encrypted outbox is ready for product flows, but password recovery, invitation delivery, and notification email are not wired yet.

## Turn on reply drafts

Set `OPENAI_API_KEY` (and optionally `OPENAI_MODEL`), restart the worker, publish some knowledge, then enable drafts in **Settings → Reply assistant**. Drafts appear in conversations for staff to use, edit or reject; the assistant never sends.

## Checks before deploying

```sh
make vet test            # Go static analysis and unit tests
make test-integration    # against TEST_DATABASE_URL
make web-check           # frontend typecheck, lint, tests
make build               # frontend build plus API and worker binaries
```

Apply migrations before starting the API. Keep `.env` out of source control.
