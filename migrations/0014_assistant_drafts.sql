-- Minimal tenant-level assistant configuration and one suggestion per inbound
-- message. Sending remains a human action; no policy or model output can send.
CREATE TABLE assistant_settings (
    org_id          uuid PRIMARY KEY REFERENCES organizations(id) ON DELETE CASCADE,
    enabled         boolean NOT NULL DEFAULT false,
    instructions    text NOT NULL DEFAULT '',
    updated_by      uuid NULL REFERENCES users(id) ON DELETE SET NULL,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now()
);

CREATE TRIGGER assistant_settings_set_updated_at
    BEFORE UPDATE ON assistant_settings
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

ALTER TABLE drafts
    ADD COLUMN source_message_id uuid NULL REFERENCES messages(id) ON DELETE SET NULL;

CREATE UNIQUE INDEX drafts_source_message_key
    ON drafts (source_message_id)
    WHERE source_message_id IS NOT NULL;
