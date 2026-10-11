-- 0001_identity.sql
-- Owns: organizations, application users, memberships, sessions, audit events.
--
-- Decisions recorded here:
--   * citext for email addresses: case-insensitive uniqueness is a real product
--     requirement, and normalising by hand in three languages is a bug farm.
--   * ids are application-generated UUID v7 (see internal/platform/ids) so
--     append-heavy tables keep B-tree locality; gen_random_uuid() remains as a
--     default for seed rows and manual SQL.
--   * statuses are text + CHECK rather than PostgreSQL enums, because enum
--     value changes require locks and cannot be rolled back cleanly.
--   * audit_events is append-only, enforced by trigger, not by convention.
--   * organizations and users are the only tables without org_id; everything
--     else is tenant-scoped from birth.

CREATE EXTENSION IF NOT EXISTS citext;
CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE OR REPLACE FUNCTION set_updated_at() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    NEW.updated_at = now();
    RETURN NEW;
END;
$$;

CREATE TABLE organizations (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name            text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 200),
    -- Human-facing identifier used in URLs and support conversations.
    slug            text        NOT NULL CHECK (slug ~ '^[a-z0-9][a-z0-9-]{1,58}[a-z0-9]$'),
    timezone        text        NOT NULL DEFAULT 'UTC',
    -- Every new organization starts in draft: the assistant cannot act until a
    -- human has completed onboarding and published a workflow.
    status          text        NOT NULL DEFAULT 'draft'
                    CHECK (status IN ('draft','active','suspended','archived')),
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT organizations_slug_key UNIQUE (slug)
);

CREATE TRIGGER organizations_set_updated_at
    BEFORE UPDATE ON organizations
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE users (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    email           citext      NOT NULL,
    display_name    text        NOT NULL DEFAULT '',
    -- argon2id encoded string ("argon2id$v=19$m=...,t=...,p=...$salt$hash").
    -- NULL means this identity is asserted by an external IdP (Supabase Auth)
    -- and matched through auth_subject; the app never stores a plaintext
    -- password anywhere.
    password_hash   text        NULL,
    -- Subject claim from the external identity provider, if any.
    auth_subject    text        NULL,
    status          text        NOT NULL DEFAULT 'active'
                    CHECK (status IN ('active','disabled')),
    last_login_at   timestamptz NULL,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT users_email_key UNIQUE (email),
    CONSTRAINT users_auth_subject_key UNIQUE (auth_subject),
    CONSTRAINT users_credentials_or_subject_check CHECK (
        (password_hash IS NOT NULL) OR (auth_subject IS NOT NULL)
    )
);

CREATE TRIGGER users_set_updated_at
    BEFORE UPDATE ON users
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE organization_memberships (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id          uuid        NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    user_id         uuid        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    -- owner  : cannot be removed while they are the last owner
    -- admin  : manages channels, agents, policies and approvals
    -- agent  : works the inbox, cannot change automation policy
    role            text        NOT NULL DEFAULT 'agent'
                    CHECK (role IN ('owner','admin','agent')),
    status          text        NOT NULL DEFAULT 'active'
                    CHECK (status IN ('invited','active','revoked')),
    invited_by      uuid        NULL REFERENCES users(id) ON DELETE SET NULL,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT organization_memberships_org_user_key UNIQUE (org_id, user_id)
);

CREATE INDEX organization_memberships_user_idx
    ON organization_memberships (user_id) WHERE status = 'active';

CREATE TRIGGER organization_memberships_set_updated_at
    BEFORE UPDATE ON organization_memberships
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Application-issued sessions for AUTH_MODE=app. Only a hash of the opaque
-- bearer token is stored, so a database dump cannot mint a live session.
CREATE TABLE auth_sessions (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         uuid        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash      text        NOT NULL,
    -- The presented token is never stored; the first 8 hex characters let an
    -- operator identify a session in support conversations.
    token_hint      text        NOT NULL,
    expires_at      timestamptz NOT NULL,
    revoked_at      timestamptz NULL,
    last_used_at    timestamptz NULL,
    created_ip      inet        NULL,
    user_agent      text        NOT NULL DEFAULT '',
    created_at      timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT auth_sessions_token_hash_key UNIQUE (token_hash),
    CONSTRAINT auth_sessions_expiry_after_creation_check CHECK (expires_at > created_at)
);

CREATE INDEX auth_sessions_user_idx ON auth_sessions (user_id) WHERE revoked_at IS NULL;

-- The single append-only record of anything a human or the assistant is
-- accountable for. target_id is not a foreign key on purpose: audit must
-- survive the deletion of what it describes, and a tenant that asks to be
-- erased is handled by the retention job, not by cascade.
CREATE TABLE audit_events (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id          uuid        NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    actor_type      text        NOT NULL
                    CHECK (actor_type IN ('user','worker','agent','system','provider','approval')),
    actor_id        text        NULL,
    action          text        NOT NULL,
    target_type     text        NOT NULL,
    target_id       uuid        NOT NULL,
    outcome         text        NOT NULL DEFAULT 'succeeded'
                    CHECK (outcome IN ('succeeded','failed','denied','unknown')),
    -- Why a decision was made, in operator language, whenever the action was
    -- automated or refused.
    reason          text        NULL,
    correlation_id  text        NULL,
    request_id      text        NULL,
    metadata        jsonb       NOT NULL DEFAULT '{}'::jsonb,
    created_at      timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT audit_events_action_length_check CHECK (char_length(action) <= 200),
    CONSTRAINT audit_events_no_blank_action CHECK (btrim(action) <> '')
);

CREATE INDEX audit_events_org_time_idx ON audit_events (org_id, created_at DESC);
CREATE INDEX audit_events_target_idx ON audit_events (org_id, target_type, target_id, created_at DESC);
CREATE INDEX audit_events_correlation_idx ON audit_events (correlation_id) WHERE correlation_id IS NOT NULL;

CREATE OR REPLACE FUNCTION audit_events_is_append_only() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'audit_events is append-only; % is not permitted', TG_OP
        USING ERRCODE = 'insufficient_privilege';
END;
$$;

CREATE TRIGGER audit_events_reject_mutation
    BEFORE UPDATE OR DELETE ON audit_events
    FOR EACH ROW EXECUTE FUNCTION audit_events_is_append_only();
