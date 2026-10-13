CREATE TABLE email_reply_templates (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id      uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    label       citext NOT NULL CHECK (char_length(trim(label::text)) BETWEEN 1 AND 120),
    subject     text NOT NULL DEFAULT '' CHECK (char_length(subject) <= 998),
    body_text   text NOT NULL CHECK (char_length(trim(body_text)) BETWEEN 1 AND 10000),
    created_by  uuid NULL REFERENCES users(id) ON DELETE SET NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT email_reply_templates_org_label_key UNIQUE (org_id, label)
);

CREATE INDEX email_reply_templates_org_label_idx ON email_reply_templates (org_id, label);

CREATE TRIGGER email_reply_templates_set_updated_at
    BEFORE UPDATE ON email_reply_templates
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
