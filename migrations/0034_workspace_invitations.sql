-- Workspace invitations are single-use links an owner shares with a teammate.
-- Possession of the link is the credential: only its SHA-256 digest is stored,
-- it expires, and it can be accepted once or revoked. There is no email
-- delivery, so an invitation is never matched to an address.
CREATE TABLE workspace_invitations (
    id              uuid PRIMARY KEY,
    org_id          uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    role            text NOT NULL CHECK (role IN ('owner','admin','agent')),
    note            text NOT NULL DEFAULT '' CHECK (char_length(note) <= 200),
    token_hash      text NOT NULL UNIQUE CHECK (token_hash ~ '^[0-9a-f]{64}$'),
    created_by      uuid NOT NULL REFERENCES users(id),
    created_at      timestamptz NOT NULL DEFAULT now(),
    expires_at      timestamptz NOT NULL,
    accepted_by     uuid NULL REFERENCES users(id),
    accepted_at     timestamptz NULL,
    revoked_at      timestamptz NULL,
    CONSTRAINT workspace_invitations_expiry_check CHECK (expires_at > created_at),
    CONSTRAINT workspace_invitations_accepted_check CHECK ((accepted_by IS NULL) = (accepted_at IS NULL)),
    CONSTRAINT workspace_invitations_single_outcome_check CHECK (accepted_at IS NULL OR revoked_at IS NULL)
);

CREATE INDEX workspace_invitations_open_idx
    ON workspace_invitations (org_id, created_at DESC)
    WHERE accepted_at IS NULL AND revoked_at IS NULL;
