CREATE TABLE outbound_webhook_endpoints (
    org_id uuid PRIMARY KEY REFERENCES organizations(id) ON DELETE CASCADE,
    url text NOT NULL CHECK (url LIKE 'https://%'),
    signing_secret_ciphertext text NOT NULL CHECK (signing_secret_ciphertext LIKE 'enc:v1:%'),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE outbound_deliveries (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    event_type text NOT NULL CHECK (event_type IN ('lead_qualified', 'conversation_handoff')),
    payload jsonb NOT NULL CHECK (jsonb_typeof(payload) = 'object'),
    state text NOT NULL DEFAULT 'requested' CHECK (state IN ('requested', 'executed', 'confirmed', 'failed')),
    requested_at timestamptz NOT NULL DEFAULT now(),
    executed_at timestamptz,
    confirmed_at timestamptz,
    failed_at timestamptz,
    status_code integer CHECK (status_code BETWEEN 100 AND 599),
    attempt_count integer NOT NULL DEFAULT 0 CHECK (attempt_count BETWEEN 0 AND 5),
    next_attempt_at timestamptz NOT NULL DEFAULT now(),
    last_error text NOT NULL DEFAULT '',
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (org_id, id),
    CHECK ((state = 'requested' AND attempt_count = 0 AND executed_at IS NULL AND confirmed_at IS NULL AND failed_at IS NULL)
        OR (state = 'executed' AND attempt_count > 0 AND executed_at IS NOT NULL AND confirmed_at IS NULL AND failed_at IS NULL)
        OR (state = 'confirmed' AND attempt_count > 0 AND executed_at IS NOT NULL AND confirmed_at IS NOT NULL AND failed_at IS NULL)
        OR (state = 'failed' AND attempt_count > 0 AND executed_at IS NOT NULL AND confirmed_at IS NULL AND failed_at IS NOT NULL))
);

CREATE INDEX outbound_deliveries_due ON outbound_deliveries(next_attempt_at, requested_at)
    WHERE state IN ('requested', 'failed') AND attempt_count < 5;
CREATE INDEX outbound_deliveries_org_requested ON outbound_deliveries(org_id, requested_at DESC);
