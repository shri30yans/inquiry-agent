# Email flow

Inquiry's current email adapter uses IMAP for inbound mailbox sync and SMTP for outbound replies. It does not include Gmail or Microsoft provider APIs. Email channel accounts keep inbox and outbox connection status and credentials separately.

## Connect an account

Open **Channels**, create or select an email channel, then configure the inbound IMAP and outbound SMTP settings. Each direction is stored independently; a working inbound connection does not imply the outbox is configured. Credentials are encrypted before persistence and are not returned to the browser. Configure server, port, username and password using the mailbox provider's instructions. The adapter applies configured TLS and network time limits; public-provider cleartext connections are rejected.

## Inbound mail

`workers/worker` schedules sync jobs for active email channel accounts using `EMAIL_POLL_INTERVAL_SECONDS` (45 seconds in `.env.example`). `channelsync.EmailSyncer` connects through the registered IMAP/SMTP integration, normalizes messages and sync state, then uses conversation ingestion to persist messages and attachments. Provider/thread identifiers and database constraints support retry-safe ingestion. Staff can request an account sync through the channel API/UI.

## Replies and attachments

The shared delivery coordinator reserves an outbound message and send intent before dispatch. SMTP sends use the linked outbox credentials. Provider outcomes are stored on the outbound message; an uncertain send is not automatically sent again and is available for reconciliation. Email reply templates are workspace-owned saved replies.

Inbound attachments are placed in private blob storage and linked to messages. Staff uploads are staged with limits and expiry; the worker expires abandoned staged files. The API and worker must use the same durable `FILE_STORAGE_ROOT` in deployments where both processes need the files.

Product transactional email is separate from customer mailbox mail. The worker's transactional outbox supports console, SES and SMTP senders; the console sender is the `.env.example` development default. SES bounce/complaint events can be received at `/webhooks/email/ses` when the configured topic ARN is set.
