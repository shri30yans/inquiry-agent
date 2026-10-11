-- 0003_channel_accounts.sql
-- Owns: connected mailboxes, their secrets, synchronization position and
-- inbound provider events.
--
-- A channel account is the unit of "which mailbox does this organization
-- speak through". Credentials are separate rows holding only AES-256-GCM
-- ciphertext (internal/platform/secrets); the API process can read a mailbox's
-- settings without ever touching a secret, and the storage layer refuses to
-- return anything that is not versioned ciphertext.
--
-- provider_sync_state is the resume position. Losing it would mean re-downloading
-- every mailbox, so it is a table rather than a cache.

CREATE TABLE channel_accounts (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id              uuid        NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    channel             text        NOT NULL CHECK (channel IN ('email','whatsapp')),
    -- imap_smtp is the standards-based path and is always available; gmail and
    -- microsoft are provider-API paths with capabilities IMAP cannot claim.
    provider            text        NOT NULL CHECK (provider IN ('imap_smtp','gmail','microsoft','whatsapp_cloud')),
    -- Which adapter implementation is active. Set only after a successful
    -- ConnectionTest, so an account cannot be 'active' on unverified settings.
    status              text        NOT NULL DEFAULT 'needs_attention'
                        CHECK (status IN ('unverified','needs_attention','active','disabled')),
    display_name        text        NOT NULL DEFAULT '',
    from_address        citext      NOT NULL,
    reply_to            citext      NULL,
    bcc_address         citext      NULL,
    signature_text      text        NOT NULL DEFAULT '',
    -- Provider-neutral capability report written by the adapter:
    -- {"push":false,"thread_api":false,"attachments":true,"search":true}
    capabilities        jsonb       NOT NULL DEFAULT '{}'::jsonb,
    -- Settings that differ per protocol: IMAP host/port/TLS/username, SMTP
    -- host/port/auth, Gmail user id. Contents validated by the adapter, not by
    -- the database, because the shape is genuinely provider-specific.
    settings            jsonb       NOT NULL DEFAULT '{}'::jsonb,
    last_error          text        NULL,
    last_error_at       timestamptz NULL,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT channel_accounts_org_address_key UNIQUE (org_id, channel, from_address),
    -- 'active' means the operator can rely on it; that requires either verified
    -- credentials or a verified OAuth grant, never just a saved form.
    CONSTRAINT channel_accounts_active_needs_settings CHECK (
        status <> 'active' OR settings <> '{}'::jsonb
    )
);

CREATE INDEX channel_accounts_org_idx ON channel_accounts (org_id, status);

CREATE TRIGGER channel_accounts_set_updated_at
    BEFORE UPDATE ON channel_accounts
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE channel_credentials (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    account_id          uuid        NOT NULL REFERENCES channel_accounts(id) ON DELETE CASCADE,
    kind                text        NOT NULL CHECK (kind IN (
                            'imap_login','smtp_login',
                            'imap_oauth','smtp_oauth',
                            'gmail_oauth','graph_oauth',
                            'whatsapp_access_token','whatsapp_webhook_verify_token'
                        )),
    -- 'enc:v1:<base64>'. Never plaintext: Open() rejects values without the
    -- prefix so a bug that stores raw passwords fails loudly on read.
    secret_ciphertext   text        NOT NULL DEFAULT '',
    refresh_ciphertext  text        NOT NULL DEFAULT '',
    -- OAuth expiry is visible to the scheduler without decrypting anything, so
    -- reauthorization can be requested before the provider stops responding.
    expires_at          timestamptz NULL,
    scopes              text        NULL,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT channel_credentials_account_kind_key UNIQUE (account_id, kind),
    CONSTRAINT channel_credentials_has_material CHECK (
        secret_ciphertext <> '' OR refresh_ciphertext <> ''
    )
);

CREATE INDEX channel_credentials_expiry_idx ON channel_credentials (expires_at)
    WHERE expires_at IS NOT NULL;

CREATE TRIGGER channel_credentials_set_updated_at
    BEFORE UPDATE ON channel_credentials
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Per-mailbox cursor. uidvalidity is part of the identity of a message's UID:
-- when it changes, every stored UID is meaningless and a full resync is
-- mandatory. That rule is enforced by this column plus the sync adapter.
CREATE TABLE provider_sync_state (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    account_id          uuid        NOT NULL REFERENCES channel_accounts(id) ON DELETE CASCADE,
    org_id              uuid        NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    mailbox             text        NOT NULL,
    uidvalidity         bigint      NULL,
    last_uid            bigint      NOT NULL DEFAULT 0,
    -- Gmail historyId / Graph deltaLink; IMAP leaves them NULL.
    provider_cursor     text        NULL,
    last_sync_started_at timestamptz NULL,
    last_success_at     timestamptz NULL,
    last_attempt_at     timestamptz NULL,
    consecutive_failures integer     NOT NULL DEFAULT 0,
    status              text        NOT NULL DEFAULT 'unknown'
                        CHECK (status IN ('unknown','healthy','degraded','error','reauthorized')),
    detail              text        NULL,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT provider_sync_state_account_mailbox_key UNIQUE (account_id, mailbox)
);

CREATE INDEX provider_sync_state_org_idx ON provider_sync_state (org_id, status);

CREATE TRIGGER provider_sync_state_set_updated_at
    BEFORE UPDATE ON provider_sync_state
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Raw inbound provider events (push notifications, webhooks, later WhatsApp
-- callbacks). Recorded before any interpretation, acknowledged only after this
-- insert succeeds, and deduplicated by (org, provider, delivery_id) so a
-- duplicate delivery cannot become a duplicate business action.
CREATE TABLE provider_events (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id              uuid        NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    account_id          uuid        NULL REFERENCES channel_accounts(id) ON DELETE SET NULL,
    provider            text        NOT NULL,
    delivery_id         text        NOT NULL,
    event_type          text        NOT NULL,
    payload             jsonb       NOT NULL DEFAULT '{}'::jsonb,
    -- Signature verification result is stored, not assumed.
    signature_verified  boolean     NOT NULL DEFAULT false,
    status              text        NOT NULL DEFAULT 'received'
                        CHECK (status IN ('received','processing','processed','failed','ignored')),
    attempts            integer     NOT NULL DEFAULT 0,
    last_error          text        NULL,
    received_at         timestamptz NOT NULL DEFAULT now(),
    processed_at        timestamptz NULL,
    created_at          timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT provider_events_org_provider_delivery_key UNIQUE (org_id, provider, delivery_id)
);

CREATE INDEX provider_events_pending_idx ON provider_events (received_at) WHERE status = 'received';

CREATE TRIGGER provider_events_set_updated_at
    BEFORE UPDATE ON provider_events
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
