CREATE TABLE transactional_email_events (
    sns_message_id text PRIMARY KEY,
    event_type text NOT NULL CHECK (event_type IN ('bounce', 'complaint')),
    received_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE transactional_email_suppressions (
    recipient text PRIMARY KEY,
    reason text NOT NULL CHECK (reason IN ('bounce', 'complaint')),
    sns_message_id text NOT NULL REFERENCES transactional_email_events(sns_message_id),
    created_at timestamptz NOT NULL DEFAULT now()
);
