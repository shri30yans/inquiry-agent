UPDATE message_attachments SET status='staged' WHERE status='sending';

ALTER TABLE message_attachments
    DROP CONSTRAINT message_attachments_status_check,
    DROP CONSTRAINT message_attachments_state_check,
    DROP CONSTRAINT message_attachments_stored_key_check;

ALTER TABLE message_attachments
    ADD CONSTRAINT message_attachments_status_check
        CHECK (status IN ('staged','stored','failed','too_large')),
    ADD CONSTRAINT message_attachments_state_check CHECK (
        (status='staged' AND message_id IS NULL AND storage_key IS NOT NULL AND uploaded_by IS NOT NULL AND expires_at IS NOT NULL)
        OR (status<>'staged' AND message_id IS NOT NULL AND expires_at IS NULL)
    ),
    ADD CONSTRAINT message_attachments_stored_key_check CHECK (
        (status='stored') = (storage_key IS NOT NULL AND checksum_sha256 IS NOT NULL)
    );
