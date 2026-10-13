CREATE TABLE delivery_reconciliation_events (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id          uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    message_id      uuid NOT NULL REFERENCES messages(id) ON DELETE CASCADE,
    actor_user_id   uuid NULL REFERENCES users(id) ON DELETE SET NULL,
    previous_status text NOT NULL CHECK (previous_status = 'unknown'),
    resolved_status text NOT NULL CHECK (resolved_status IN ('delivered','failed')),
    reason          text NOT NULL CHECK (char_length(trim(reason)) BETWEEN 1 AND 1000),
    created_at      timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX delivery_reconciliation_events_message_idx
    ON delivery_reconciliation_events (org_id, message_id, created_at DESC);
