ALTER TABLE channel_accounts DROP CONSTRAINT channel_accounts_email_directions_check;
ALTER TABLE channel_accounts DROP COLUMN inbox_status,DROP COLUMN outbox_status;
