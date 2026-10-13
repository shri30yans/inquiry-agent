ALTER TABLE channel_credentials
    RENAME COLUMN credential_key TO kind;

ALTER TABLE channel_credentials
    ADD CONSTRAINT channel_credentials_kind_check CHECK (kind IN (
        'imap_login','smtp_login','imap_oauth','smtp_oauth',
        'gmail_oauth','graph_oauth',
        'whatsapp_access_token','whatsapp_webhook_verify_token'
    ));

ALTER TABLE channel_credentials
    RENAME CONSTRAINT channel_credentials_account_credential_key_key
    TO channel_credentials_account_kind_key;
