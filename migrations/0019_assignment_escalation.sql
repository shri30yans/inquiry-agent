CREATE TABLE conversation_assignment_events (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id          uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    conversation_id uuid NOT NULL REFERENCES conversations(id) ON DELETE CASCADE,
    previous_user_id uuid NULL REFERENCES users(id) ON DELETE SET NULL,
    assigned_user_id uuid NULL REFERENCES users(id) ON DELETE SET NULL,
    actor_user_id   uuid NULL REFERENCES users(id) ON DELETE SET NULL,
    source          text NOT NULL CHECK (source IN ('manual','escalation')),
    created_at      timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX conversation_assignment_events_conversation_idx
    ON conversation_assignment_events (org_id, conversation_id, created_at DESC);

CREATE TABLE escalation_rules (
    id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id            uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    name              text NOT NULL CHECK (char_length(trim(name)) BETWEEN 1 AND 120),
    match_text        text NOT NULL CHECK (char_length(trim(match_text)) BETWEEN 1 AND 200),
    assigned_user_id  uuid NULL,
    priority          smallint NOT NULL DEFAULT 100 CHECK (priority BETWEEN 0 AND 1000),
    enabled           boolean NOT NULL DEFAULT true,
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT escalation_rules_org_name_key UNIQUE (org_id, name),
    CONSTRAINT escalation_rules_org_assignee_fkey
        FOREIGN KEY (org_id, assigned_user_id)
        REFERENCES organization_memberships(org_id, user_id) ON DELETE SET NULL (assigned_user_id)
);

CREATE INDEX escalation_rules_enabled_priority_idx
    ON escalation_rules (org_id, priority DESC, created_at)
    WHERE enabled;

CREATE TRIGGER escalation_rules_set_updated_at
    BEFORE UPDATE ON escalation_rules
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE conversation_escalations (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id          uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    conversation_id uuid NOT NULL REFERENCES conversations(id) ON DELETE CASCADE,
    source_message_id uuid NOT NULL REFERENCES messages(id) ON DELETE CASCADE,
    rule_id         uuid NULL REFERENCES escalation_rules(id) ON DELETE SET NULL,
    reason          text NOT NULL,
    created_at      timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT conversation_escalations_source_message_key UNIQUE (source_message_id)
);

CREATE INDEX conversation_escalations_conversation_idx
    ON conversation_escalations (org_id, conversation_id, created_at DESC);
