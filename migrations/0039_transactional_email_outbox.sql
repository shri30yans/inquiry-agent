-- Transactional mail stores only encrypted template data. Provider delivery is
-- at-least-once: a worker crash after remote acceptance can cause a retry.
CREATE TABLE transactional_email_outbox (
    id uuid PRIMARY KEY,
    idempotency_key text NOT NULL UNIQUE,
    recipient text NOT NULL,
    template text NOT NULL,
    payload_ciphertext text NOT NULL,
    payload_hash bytea NOT NULL,
    status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'processing', 'sent', 'dead')),
    attempts integer NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    next_attempt_at timestamptz NOT NULL DEFAULT now(),
    lease_until timestamptz,
    lease_token uuid,
    provider_message_id text,
    last_error text,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    sent_at timestamptz,
    CONSTRAINT transactional_email_lease_check CHECK ((status = 'processing') = (lease_until IS NOT NULL AND lease_token IS NOT NULL)),
    CONSTRAINT transactional_email_sent_check CHECK ((status = 'sent') = (sent_at IS NOT NULL))
);

CREATE INDEX transactional_email_outbox_due_idx
    ON transactional_email_outbox (next_attempt_at, created_at)
    WHERE status IN ('pending', 'processing');
