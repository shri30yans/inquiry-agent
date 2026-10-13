CREATE TABLE saved_views (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id          uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    scope           text NOT NULL CHECK (scope IN ('inbox','pipeline','contacts')),
    name            text NOT NULL CHECK (char_length(trim(name)) BETWEEN 1 AND 100),
    visibility      text NOT NULL CHECK (visibility IN ('personal','shared')),
    owner_user_id   uuid NULL REFERENCES users(id) ON DELETE CASCADE,
    created_by      uuid NULL REFERENCES users(id) ON DELETE SET NULL,
    filters         jsonb NOT NULL CHECK (jsonb_typeof(filters)='object'),
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT saved_views_visibility_owner_check CHECK (
        (visibility='personal' AND owner_user_id IS NOT NULL)
        OR (visibility='shared' AND owner_user_id IS NULL)
    )
);

CREATE UNIQUE INDEX saved_views_shared_name_idx
    ON saved_views (org_id,scope,lower(name)) WHERE visibility='shared';
CREATE UNIQUE INDEX saved_views_personal_name_idx
    ON saved_views (org_id,scope,owner_user_id,lower(name)) WHERE visibility='personal';
CREATE INDEX saved_views_scope_idx ON saved_views (org_id,scope,visibility,name);
CREATE TRIGGER saved_views_set_updated_at BEFORE UPDATE ON saved_views
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
