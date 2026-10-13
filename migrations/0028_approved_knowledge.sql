ALTER TABLE drafts ADD COLUMN knowledge_context jsonb NOT NULL DEFAULT '[]'::jsonb
    CHECK (jsonb_typeof(knowledge_context)='array');

CREATE TABLE knowledge_items (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id          uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    series_id       uuid NOT NULL DEFAULT gen_random_uuid(),
    version         integer NOT NULL DEFAULT 1 CHECK (version > 0),
    supersedes_id   uuid NULL,
    kind            text NOT NULL DEFAULT 'faq'
                    CHECK (kind IN ('faq','policy','pricing','product','service','hours','other')),
    title           text NOT NULL CHECK (char_length(trim(title)) BETWEEN 1 AND 200),
    body            text NOT NULL CHECK (char_length(trim(body)) BETWEEN 1 AND 12000),
    source_label    text NOT NULL DEFAULT '' CHECK (char_length(source_label) <= 160),
    source_url      text NOT NULL DEFAULT '' CHECK (char_length(source_url) <= 2000),
    tags            text[] NOT NULL DEFAULT ARRAY[]::text[],
    status          text NOT NULL DEFAULT 'draft'
                    CHECK (status IN ('draft','published','archived')),
    approved_by     uuid NULL REFERENCES users(id) ON DELETE SET NULL,
    approved_at     timestamptz NULL,
    expires_at      timestamptz NULL,
    search_tsv      tsvector NOT NULL DEFAULT ''::tsvector,
    created_by      uuid NULL REFERENCES users(id) ON DELETE SET NULL,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT knowledge_version_key UNIQUE (org_id,series_id,version),
    CONSTRAINT knowledge_id_org_key UNIQUE (id,org_id),
    CONSTRAINT knowledge_parent_org_fkey FOREIGN KEY (supersedes_id,org_id)
        REFERENCES knowledge_items(id,org_id) ON DELETE CASCADE,
    CONSTRAINT knowledge_no_self_parent CHECK (supersedes_id IS NULL OR supersedes_id <> id),
    CONSTRAINT knowledge_approval_check CHECK (
        status <> 'published' OR (approved_by IS NOT NULL AND approved_at IS NOT NULL)
    )
);

CREATE UNIQUE INDEX knowledge_one_child_version_idx ON knowledge_items (org_id,supersedes_id)
    WHERE supersedes_id IS NOT NULL;
CREATE UNIQUE INDEX knowledge_one_published_version_idx ON knowledge_items (org_id,series_id)
    WHERE status='published';
CREATE INDEX knowledge_search_idx ON knowledge_items USING GIN (search_tsv);
CREATE INDEX knowledge_org_status_idx ON knowledge_items (org_id,status,kind,updated_at DESC);

CREATE OR REPLACE FUNCTION knowledge_items_build_search_vector() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    NEW.search_tsv :=
        setweight(to_tsvector('simple',coalesce(NEW.title,'')),'A') ||
        setweight(to_tsvector('simple',coalesce(NEW.body,'')),'B') ||
        setweight(to_tsvector('simple',array_to_string(coalesce(NEW.tags,ARRAY[]::text[]),' ')),'C');
    RETURN NEW;
END;
$$;

CREATE TRIGGER knowledge_items_build_search_vector
    BEFORE INSERT OR UPDATE OF title,body,tags ON knowledge_items
    FOR EACH ROW EXECUTE FUNCTION knowledge_items_build_search_vector();
CREATE TRIGGER knowledge_items_set_updated_at
    BEFORE UPDATE ON knowledge_items
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE knowledge_events (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id          uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    item_id         uuid NOT NULL,
    actor_user_id   uuid NULL REFERENCES users(id) ON DELETE SET NULL,
    kind            text NOT NULL CHECK (kind IN ('created','edited','published','archived','superseded')),
    details         jsonb NOT NULL DEFAULT '{}'::jsonb,
    created_at      timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT knowledge_events_item_org_fkey FOREIGN KEY (item_id,org_id)
        REFERENCES knowledge_items(id,org_id) ON DELETE CASCADE
);
CREATE INDEX knowledge_events_item_idx ON knowledge_events (org_id,item_id,created_at DESC);
