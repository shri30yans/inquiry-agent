CREATE TABLE message_templates (
    id                      uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id                  uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    account_id              uuid NOT NULL REFERENCES channel_accounts(id) ON DELETE CASCADE,
    label                   text NOT NULL CHECK (char_length(trim(label)) BETWEEN 1 AND 120),
    provider_template_name  text NOT NULL CHECK (provider_template_name ~ '^[a-z0-9_]+$'),
    language                text NOT NULL CHECK (language ~ '^[a-z]{2,3}_[A-Z]{2}$'),
    body_parameter_count    smallint NOT NULL DEFAULT 0 CHECK (body_parameter_count BETWEEN 0 AND 20),
    created_at              timestamptz NOT NULL DEFAULT now(),
    updated_at              timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT message_templates_org_account_name_language_key
        UNIQUE (org_id, account_id, provider_template_name, language)
);

CREATE INDEX message_templates_org_account_idx
    ON message_templates (org_id, account_id, label);

CREATE TRIGGER message_templates_set_updated_at
    BEFORE UPDATE ON message_templates
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

ALTER TABLE messages ADD COLUMN template_name text NULL;
