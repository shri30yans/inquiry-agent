ALTER TABLE escalation_rules
    ADD COLUMN sla_minutes integer NOT NULL DEFAULT 0
        CHECK (sla_minutes BETWEEN 0 AND 10080);

ALTER TABLE conversation_escalations
    ADD COLUMN sla_due_at timestamptz NULL,
    ADD COLUMN sla_notified_at timestamptz NULL;

CREATE INDEX conversation_escalations_sla_due_idx
    ON conversation_escalations (sla_due_at)
    WHERE sla_due_at IS NOT NULL AND sla_notified_at IS NULL;

CREATE TABLE notifications (
    id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id            uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    user_id           uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    conversation_id   uuid NOT NULL REFERENCES conversations(id) ON DELETE CASCADE,
    notification_key  text NOT NULL,
    title             text NOT NULL CHECK (char_length(trim(title)) BETWEEN 1 AND 160),
    body              text NOT NULL CHECK (char_length(trim(body)) BETWEEN 1 AND 1000),
    read_at           timestamptz NULL,
    created_at        timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT notifications_org_user_key UNIQUE (org_id, user_id, notification_key),
    CONSTRAINT notifications_user_membership_fkey
        FOREIGN KEY (org_id,user_id)
        REFERENCES organization_memberships(org_id,user_id) ON DELETE CASCADE
);

CREATE INDEX notifications_user_unread_idx
    ON notifications (org_id, user_id, created_at DESC)
    WHERE read_at IS NULL;
