ALTER TABLE conversations ADD CONSTRAINT conversations_id_org_key UNIQUE (id,org_id);
ALTER TABLE messages ADD CONSTRAINT messages_id_org_key UNIQUE (id,org_id);

CREATE TABLE message_attachments (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id          uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    conversation_id uuid NOT NULL,
    message_id      uuid NULL,
    storage_key     uuid NULL UNIQUE,
    filename        text NOT NULL CHECK (char_length(trim(filename)) BETWEEN 1 AND 255),
    content_type    text NOT NULL DEFAULT 'application/octet-stream',
    size_bytes      bigint NOT NULL DEFAULT 0 CHECK (size_bytes >= 0),
    checksum_sha256 text NULL CHECK (checksum_sha256 IS NULL OR checksum_sha256 ~ '^[0-9a-f]{64}$'),
    inline_display  boolean NOT NULL DEFAULT false,
    status          text NOT NULL CHECK (status IN ('staged','stored','failed','too_large')),
    failure_detail  text NULL,
    uploaded_by     uuid NULL,
    expires_at      timestamptz NULL,
    created_at      timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT message_attachments_conversation_org_fkey
        FOREIGN KEY (conversation_id,org_id) REFERENCES conversations(id,org_id) ON DELETE CASCADE,
    CONSTRAINT message_attachments_message_org_fkey
        FOREIGN KEY (message_id,org_id) REFERENCES messages(id,org_id) ON DELETE CASCADE,
    CONSTRAINT message_attachments_uploader_org_fkey
        FOREIGN KEY (org_id,uploaded_by) REFERENCES organization_memberships(org_id,user_id) ON DELETE CASCADE,
    CONSTRAINT message_attachments_state_check CHECK (
        (status='staged' AND message_id IS NULL AND storage_key IS NOT NULL AND uploaded_by IS NOT NULL AND expires_at IS NOT NULL)
        OR (status<>'staged' AND message_id IS NOT NULL AND expires_at IS NULL)
    ),
    CONSTRAINT message_attachments_stored_key_check CHECK (
        (status='stored') = (storage_key IS NOT NULL AND checksum_sha256 IS NOT NULL)
    )
);

CREATE INDEX message_attachments_message_idx ON message_attachments (org_id,message_id) WHERE message_id IS NOT NULL;
CREATE INDEX message_attachments_staged_expiry_idx ON message_attachments (expires_at) WHERE status='staged';
