ALTER TABLE channel_accounts DROP CONSTRAINT channel_accounts_provider_channel_check;
ALTER TABLE channel_accounts ADD CONSTRAINT channel_accounts_provider_check
    CHECK (provider IN ('imap_smtp','gmail','microsoft','whatsapp_cloud'));
