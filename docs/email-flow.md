# Connect an email inbox and outbox

Inquiry uses standard mail protocols. The inbox receives mail over IMAP, and replies leave over SMTP. A mailbox from Gmail, Microsoft, or another provider works only when that provider enables these protocols for the account. Inquiry does not use Gmail or Microsoft APIs.

## Connect

1. In **Channels**, choose **Email** and enter the mailbox address.
2. Under **Inbox**, enter the incoming mail server, port, username and password, then choose **Link inbox**. This enables inbound sync.
3. Under **Outbox**, enter the outgoing mail server, port, username and password, then choose **Link outbox**. This enables replies. The two directions can use different servers and credentials, and can be linked separately.

Secure transport is enabled by default. The adapter uses the common secure ports and refuses cleartext connections to public mailbox providers. Use the server, port and password instructions from your mail provider. Some providers require an app password when multi-factor authentication is enabled.

Credentials are encrypted before they are stored. They are not returned to the browser after saving. When editing a connection, leave a password field blank to keep its saved credential.

## Mail flow

The worker polls linked inboxes on `EMAIL_POLL_INTERVAL_SECONDS`. Use the refresh control on an email channel to request an immediate sync. Replies require a linked outbox and are saved with the provider's reported delivery state. Linking or updating one direction does not invalidate the other direction.

The browser and HTTP API use provider-neutral inbox/outbox settings. The linked adapter translates those into server configuration, authentication, message parsing, threading headers and an opaque sync cursor. Shared inbox code receives normalized messages and stores them in the same conversation model used by other channels.

Inbound attachments are stored privately and can be downloaded by workspace members with inbox access. Staff can upload files to an email reply; uploads are size-limited, kept as temporary staged files, and linked to the outbound message after submission. Unsent staged files expire after 24 hours and are removed by the worker.
