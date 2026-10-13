CREATE TABLE leads (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id              uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    title               text NOT NULL CHECK (char_length(trim(title)) BETWEEN 1 AND 200),
    contact_name        text NOT NULL DEFAULT '' CHECK (char_length(contact_name) <= 160),
    contact_email       citext NOT NULL DEFAULT '' CHECK (char_length(contact_email::text) <= 320),
    company             text NOT NULL DEFAULT '' CHECK (char_length(company) <= 160),
    value_minor         bigint NULL CHECK (value_minor IS NULL OR value_minor >= 0),
    currency            char(3) NOT NULL DEFAULT 'USD' CHECK (currency ~ '^[A-Z]{3}$'),
    stage               text NOT NULL DEFAULT 'new'
                        CHECK (stage IN ('new','qualified','proposal','negotiation','won','lost')),
    owner_user_id       uuid NULL REFERENCES users(id) ON DELETE SET NULL,
    conversation_id     uuid NULL,
    next_step           text NOT NULL DEFAULT '' CHECK (char_length(next_step) <= 500),
    follow_up_at        timestamptz NULL,
    loss_reason         text NOT NULL DEFAULT '' CHECK (char_length(loss_reason) <= 500),
    created_by          uuid NULL REFERENCES users(id) ON DELETE SET NULL,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    closed_at           timestamptz NULL,
    CONSTRAINT leads_conversation_org_fkey
        FOREIGN KEY (conversation_id,org_id) REFERENCES conversations(id,org_id) ON DELETE RESTRICT,
    CONSTRAINT leads_terminal_stage_check CHECK ((stage IN ('won','lost')) = (closed_at IS NOT NULL)),
    CONSTRAINT leads_lost_reason_required_check CHECK (stage <> 'lost' OR char_length(trim(loss_reason)) > 0),
    CONSTRAINT leads_id_org_key UNIQUE (id,org_id)
);

CREATE INDEX leads_pipeline_idx ON leads (org_id,stage,updated_at DESC);
CREATE INDEX leads_owner_idx ON leads (org_id,owner_user_id,stage) WHERE owner_user_id IS NOT NULL;
CREATE INDEX leads_follow_up_idx ON leads (org_id,follow_up_at) WHERE follow_up_at IS NOT NULL AND closed_at IS NULL;
CREATE UNIQUE INDEX leads_conversation_active_key ON leads (org_id,conversation_id)
    WHERE conversation_id IS NOT NULL AND stage NOT IN ('won','lost');

CREATE TRIGGER leads_set_updated_at
    BEFORE UPDATE ON leads
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE lead_events (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id          uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    lead_id         uuid NOT NULL REFERENCES leads(id) ON DELETE CASCADE,
    actor_user_id   uuid NULL REFERENCES users(id) ON DELETE SET NULL,
    kind            text NOT NULL CHECK (kind IN ('created','stage_changed','details_changed','owner_changed')),
    from_stage      text NULL CHECK (from_stage IS NULL OR from_stage IN ('new','qualified','proposal','negotiation','won','lost')),
    to_stage        text NULL CHECK (to_stage IS NULL OR to_stage IN ('new','qualified','proposal','negotiation','won','lost')),
    details         jsonb NOT NULL DEFAULT '{}'::jsonb,
    created_at      timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT lead_events_lead_org_fkey
        FOREIGN KEY (lead_id,org_id) REFERENCES leads(id,org_id) ON DELETE CASCADE
);
CREATE INDEX lead_events_lead_idx ON lead_events (org_id,lead_id,created_at DESC);
