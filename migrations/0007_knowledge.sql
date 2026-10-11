-- 0007_knowledge.sql
-- Owns: the approved facts the assistant is allowed to repeat, and where each
-- fact came from.
--
-- Retrieval is PostgreSQL full-text search. pgvector is deliberately absent:
-- semantic similarity over an unreviewed corpus is the wrong authority for a
-- price, a policy or an availability claim, and it is a dependency this product
-- should only take on when measured recall problems justify it
-- (docs/decisions/ADR-0006-knowledge-retrieval.md).
--
-- Only status='published' items may be cited by automation. A draft fact is
-- visible to humans and invisible to the assistant, which is the whole point of
-- having a knowledge module instead of pasting text into a prompt.

CREATE TABLE knowledge_sources (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id              uuid        NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    -- manual  : typed in by the owner
    -- document: extracted from an uploaded file (see file_assets)
    -- import  : bulk FAQ/pricing sheet
    kind                text        NOT NULL DEFAULT 'manual'
                        CHECK (kind IN ('manual','document','import','email_context')),
    title               text        NOT NULL,
    description         text        NOT NULL DEFAULT '',
    -- The file the source came from, when there is one. Kept so a reviewer can
    -- open the original instead of trusting the extraction.
    file_asset_id       uuid        NULL REFERENCES file_assets(id) ON DELETE SET NULL,
    owner_user_id       uuid        NULL REFERENCES users(id) ON DELETE SET NULL,
    status              text        NOT NULL DEFAULT 'active'
                        CHECK (status IN ('active','archived')),
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT knowledge_sources_title_length CHECK (char_length(title) BETWEEN 1 AND 300)
);

CREATE INDEX knowledge_sources_org_idx ON knowledge_sources (org_id, status);

CREATE TRIGGER knowledge_sources_set_updated_at
    BEFORE UPDATE ON knowledge_sources
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE knowledge_items (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id              uuid        NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    source_id           uuid        NOT NULL REFERENCES knowledge_sources(id) ON DELETE CASCADE,
    -- Versioned, append-style: correcting a fact creates version N+1 and marks
    -- N superseded. Automation may only cite the current published version, and
    -- an old answer can still be explained after the fact.
    version             integer     NOT NULL DEFAULT 1 CHECK (version > 0),
    supersedes_id       uuid        NULL REFERENCES knowledge_items(id) ON DELETE SET NULL,
    -- pricing items keep machine-readable fields in structured_data so a quoted
    -- price comes from a validated number, never from prose.
    kind                text        NOT NULL DEFAULT 'faq'
                        CHECK (kind IN ('faq','policy','pricing','service','hours','instruction','other')),
    title               text        NOT NULL,
    body                text        NOT NULL,
    structured_data     jsonb       NOT NULL DEFAULT '{}'::jsonb,
    tags                text[]      NOT NULL DEFAULT ARRAY[]::text[],
    status              text        NOT NULL DEFAULT 'draft'
                        CHECK (status IN ('draft','published','archived')),
    -- Where the fact came from, in the reviewer's own words, plus the passage
    -- offset when it was extracted from a document.
    provenance          text        NOT NULL DEFAULT '',
    source_passage      text        NULL,
    approved_by         uuid        NULL REFERENCES users(id) ON DELETE SET NULL,
    approved_at         timestamptz NULL,
    -- Facts with a shelf life (promo pricing, seasonal hours) stop being
    -- citable when they expire rather than silently becoming wrong.
    effective_from      timestamptz NULL,
    effective_until     timestamptz NULL,
    -- Weighted search vector. A trigger maintains it rather than a GENERATED
    -- column, because to_tsvector() is STABLE (its behaviour depends on the
    -- text-search configuration), and a generated column would require
    -- declaring it IMMUTABLE - a claim this project is not willing to make
    -- about somebody else's catalog. 'simple' config is used deliberately:
    -- these are short business facts, and language-specific stemming adds a
    -- configuration burden with no measured gain here.
    search_tsv          tsvector,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT knowledge_items_source_version_key UNIQUE (source_id, version),
    CONSTRAINT knowledge_items_supersedes_not_self CHECK (supersedes_id IS NULL OR supersedes_id <> id),
    CONSTRAINT knowledge_items_effective_window CHECK (
        effective_from IS NULL OR effective_until IS NULL OR effective_until > effective_from
    ),
    -- An approved fact must say who approved it, or it is not approved.
    CONSTRAINT knowledge_items_approved_needs_human CHECK (
        status <> 'published' OR (approved_by IS NOT NULL AND approved_at IS NOT NULL)
    ),
    CONSTRAINT knowledge_items_body_not_blank CHECK (btrim(body) <> '')
);

CREATE OR REPLACE FUNCTION knowledge_items_build_search_vector() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    NEW.search_tsv :=
        setweight(to_tsvector('simple', coalesce(NEW.title, '')), 'A') ||
        setweight(to_tsvector('simple', coalesce(NEW.body, '')), 'B') ||
        setweight(to_tsvector('simple', array_to_string(coalesce(NEW.tags, ARRAY[]::text[]), ' ')), 'C');
    RETURN NEW;
END;
$$;

CREATE TRIGGER knowledge_items_search_vector
    BEFORE INSERT OR UPDATE OF title, body, tags ON knowledge_items
    FOR EACH ROW EXECUTE FUNCTION knowledge_items_build_search_vector();

CREATE INDEX knowledge_items_search_idx ON knowledge_items USING GIN (search_tsv);
CREATE INDEX knowledge_items_lookup_idx ON knowledge_items (org_id, kind, status);
CREATE INDEX knowledge_items_current_idx ON knowledge_items (org_id, status) WHERE supersedes_id IS NULL;

CREATE TRIGGER knowledge_items_set_updated_at
    BEFORE UPDATE ON knowledge_items
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Which items a run actually used. Retrieval scores drift, so the citation set
-- behind a sent message is recorded rather than reconstructed later.
CREATE TABLE knowledge_citations (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id              uuid        NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    -- Filled with the run id once agent_runs exists; deliberately not a foreign
    -- key so this table does not dictate migration order.
    cited_by_type       text        NOT NULL CHECK (cited_by_type IN ('agent_run','draft','workflow_step','human')),
    cited_by_id         uuid        NOT NULL,
    knowledge_item_id   uuid        NOT NULL REFERENCES knowledge_items(id) ON DELETE CASCADE,
    -- The exact passage shown to the model, so a wrong answer can be traced to
    -- a wrong or stale source.
    passage             text        NOT NULL DEFAULT '',
    rank                integer     NOT NULL DEFAULT 0,
    ts_rank             numeric     NULL,
    created_at          timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT knowledge_citations_unique_per_item UNIQUE (cited_by_type, cited_by_id, knowledge_item_id)
);

CREATE INDEX knowledge_citations_item_idx ON knowledge_citations (knowledge_item_id);
