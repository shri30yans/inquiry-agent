-- Native email API connectors are not part of the product. Keep mailbox
-- history, mark those accounts as needing an IMAP/SMTP reconnection, and
-- remove OAuth credentials that the supported adapter cannot use.
DELETE FROM channel_credentials
WHERE credential_key IN ('gmail_oauth','graph_oauth');

UPDATE channel_accounts
SET provider='imap_smtp',
    status='needs_attention',
    settings='{}'::jsonb,
    capabilities='{}'::jsonb,
    last_error='Reconnect this mailbox using an IMAP inbox and SMTP outbox.',
    last_error_at=now()
WHERE channel='email' AND provider IN ('gmail','microsoft');

ALTER TABLE channel_accounts DROP CONSTRAINT channel_accounts_provider_check;
ALTER TABLE channel_accounts ADD CONSTRAINT channel_accounts_provider_channel_check
    CHECK ((channel='email' AND provider='imap_smtp') OR (channel='whatsapp' AND provider='whatsapp_cloud'));
