-- Cursor format and scope are provider-owned. Keep the old folder/cursor values
-- intact while removing IMAP fields from shared persistence.
ALTER TABLE provider_sync_state
    DROP CONSTRAINT provider_sync_state_account_mailbox_key;

ALTER TABLE provider_sync_state
    RENAME COLUMN mailbox TO sync_scope;

ALTER TABLE provider_sync_state
    ADD COLUMN cursor_value text NOT NULL DEFAULT '';

UPDATE provider_sync_state
SET cursor_value = CASE
    WHEN provider_cursor IS NOT NULL AND provider_cursor <> '' THEN provider_cursor
    WHEN uidvalidity IS NOT NULL THEN jsonb_build_object(
        'uidvalidity', uidvalidity,
        'last_uid', last_uid
    )::text
    ELSE ''
END;

ALTER TABLE provider_sync_state
    DROP COLUMN uidvalidity,
    DROP COLUMN last_uid,
    DROP COLUMN provider_cursor,
    ADD CONSTRAINT provider_sync_state_account_sync_scope_key UNIQUE (account_id, sync_scope);
