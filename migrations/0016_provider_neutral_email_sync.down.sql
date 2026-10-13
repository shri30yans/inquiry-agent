ALTER TABLE provider_sync_state
    DROP CONSTRAINT provider_sync_state_account_sync_scope_key;

ALTER TABLE provider_sync_state
    ADD COLUMN mailbox text,
    ADD COLUMN uidvalidity bigint,
    ADD COLUMN last_uid bigint NOT NULL DEFAULT 0,
    ADD COLUMN provider_cursor text;

UPDATE provider_sync_state
SET mailbox = sync_scope,
    uidvalidity = CASE WHEN cursor_value ~ '^\s*\{.*"uidvalidity"'
        THEN (cursor_value::jsonb->>'uidvalidity')::bigint ELSE NULL END,
    last_uid = CASE WHEN cursor_value ~ '^\s*\{.*"last_uid"'
        THEN (cursor_value::jsonb->>'last_uid')::bigint ELSE 0 END,
    provider_cursor = CASE WHEN cursor_value ~ '^\s*\{.*"uidvalidity"'
        THEN NULL ELSE NULLIF(cursor_value, '') END;

ALTER TABLE provider_sync_state
    ALTER COLUMN mailbox SET NOT NULL,
    DROP COLUMN sync_scope,
    DROP COLUMN cursor_value;

ALTER TABLE provider_sync_state
    ADD CONSTRAINT provider_sync_state_account_mailbox_key UNIQUE (account_id, mailbox);
