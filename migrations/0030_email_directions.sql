ALTER TABLE channel_accounts
    ADD COLUMN inbox_status text NOT NULL DEFAULT 'not_connected'
        CHECK (inbox_status IN ('not_connected','connected','needs_attention')),
    ADD COLUMN outbox_status text NOT NULL DEFAULT 'not_connected'
        CHECK (outbox_status IN ('not_connected','connected','needs_attention'));

UPDATE channel_accounts
SET inbox_status='connected',outbox_status='connected'
WHERE channel='email' AND status='active';

ALTER TABLE channel_accounts
    ADD CONSTRAINT channel_accounts_email_directions_check
        CHECK (
            (channel='email' AND (status<>'active' OR inbox_status='connected'))
            OR (channel<>'email' AND inbox_status='not_connected' AND outbox_status='not_connected')
        );
