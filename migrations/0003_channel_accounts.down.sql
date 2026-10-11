-- 0003_channel_accounts.down.sql
DROP TRIGGER IF EXISTS provider_events_set_updated_at ON provider_events;
DROP TABLE IF EXISTS provider_events;
DROP TRIGGER IF EXISTS provider_sync_state_set_updated_at ON provider_sync_state;
DROP TABLE IF EXISTS provider_sync_state;
DROP TRIGGER IF EXISTS channel_credentials_set_updated_at ON channel_credentials;
DROP TABLE IF EXISTS channel_credentials;
DROP TRIGGER IF EXISTS channel_accounts_set_updated_at ON channel_accounts;
DROP TABLE IF EXISTS channel_accounts;
