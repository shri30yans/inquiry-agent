-- Credential identifiers are owned by channel adapters. The platform stores
-- and opens encrypted values without maintaining a protocol-specific allowlist.
ALTER TABLE channel_credentials
    DROP CONSTRAINT channel_credentials_kind_check;

ALTER TABLE channel_credentials
    RENAME COLUMN kind TO credential_key;

ALTER TABLE channel_credentials
    RENAME CONSTRAINT channel_credentials_account_kind_key
        TO channel_credentials_account_credential_key_key;
