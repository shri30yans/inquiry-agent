-- 0011_documents.sql
-- Owns: business documents a workflow produces or a customer sends, and the
-- version history that makes "never silently overwrite a signed contract" a
-- property of the data rather than a good intention.
--
-- The bytes live in file_assets; this layer gives them business meaning.
-- A proposed edit is a NEW version with a change summary. The original row is
-- never rewritten, and a version that has been sent keeps its sent_message_id
-- forever, so what a customer actually received is reconstructable.

CREATE TABLE documents (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id              uuid        NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    title               text        NOT NULL,
    kind                text        NOT NULL DEFAULT 'other'
                        CHECK (kind IN ('quotation','contract','proposal','invoice','other')),
    status              text        NOT NULL DEFAULT 'draft'
                        CHECK (status IN ('draft','pending_approval','sent','agreed','signed','void','archived')),
    customer_id         uuid        NULL REFERENCES customers(id) ON DELETE SET NULL,
    conversation_id     uuid        NULL REFERENCES conversations(id) ON DELETE SET NULL,
    lead_id             uuid        NULL REFERENCES leads(id) ON DELETE SET NULL,
    -- The version currently in force. Pointing at a version rather than storing
    -- fields here means "current" is one explicit decision, never a stale copy.
    current_version_id  uuid        NULL,
    created_by          uuid        NULL REFERENCES users(id) ON DELETE SET NULL,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT documents_title_length CHECK (char_length(title) BETWEEN 1 AND 200)
);

CREATE INDEX documents_org_idx ON documents (org_id, kind, status, updated_at DESC);

CREATE TRIGGER documents_set_updated_at
    BEFORE UPDATE ON documents
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE document_versions (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id              uuid        NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    document_id         uuid        NOT NULL REFERENCES documents(id) ON DELETE CASCADE,
    version             integer     NOT NULL CHECK (version > 0),
    -- The produced file.
    file_asset_id       uuid        NOT NULL REFERENCES file_assets(id) ON DELETE RESTRICT,
    -- What it was produced from: an uploaded contract, a template, a prior
    -- version. Kept separately because "generated from" is the question an
    -- operator asks when a clause looks wrong.
    source_file_asset_id uuid       NULL REFERENCES file_assets(id) ON DELETE SET NULL,
    supersedes_version_id uuid      NULL REFERENCES document_versions(id) ON DELETE SET NULL,
    -- Human-language description of what changed, required for anything beyond
    -- version 1, so a diff is never something a lawyer has to rediscover.
    change_summary      text        NOT NULL DEFAULT '',
    -- A generated edit is a proposal until a human says otherwise.
    is_proposed         boolean     NOT NULL DEFAULT true,
    requires_approval   boolean     NOT NULL DEFAULT true,
    approved_by         uuid        NULL REFERENCES users(id) ON DELETE SET NULL,
    approved_at         timestamptz NULL,
    approval_id         uuid        NULL REFERENCES approvals(id) ON DELETE SET NULL,
    -- Text extracted from the file, for retrieval and diffing. Never trusted as
    -- instruction: extraction output enters prompts as untrusted data.
    extracted_text      text        NOT NULL DEFAULT '',
    extraction_status   text        NOT NULL DEFAULT 'none'
                        CHECK (extraction_status IN ('none','pending','succeeded','failed','unsupported','too_large')),
    extraction_error    text        NULL,
    -- The outbound message this version went out in, if any.
    sent_message_id     uuid        NULL REFERENCES messages(id) ON DELETE SET NULL,
    created_by_type     text        NOT NULL DEFAULT 'user'
                        CHECK (created_by_type IN ('user','agent','workflow')),
    created_at          timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT document_versions_document_version_key UNIQUE (document_id, version),
    CONSTRAINT document_versions_approval_needs_human CHECK (
        NOT requires_approval OR approved_by IS NULL OR approved_at IS NOT NULL
    ),
    CONSTRAINT document_versions_not_self_superseding CHECK (
        supersedes_version_id IS NULL OR supersedes_version_id <> id
    )
);

CREATE INDEX document_versions_document_idx ON document_versions (document_id, version DESC);

ALTER TABLE documents
    ADD CONSTRAINT documents_current_version_fk
    FOREIGN KEY (current_version_id) REFERENCES document_versions(id) ON DELETE SET NULL NOT VALID;
ALTER TABLE documents VALIDATE CONSTRAINT documents_current_version_fk;

-- A signed or sent version is frozen. The trigger is the enforcement; the
-- CHECK constraints above are documentation.
CREATE OR REPLACE FUNCTION document_versions_are_immutable() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'UPDATE' AND (OLD.sent_message_id IS NOT NULL OR OLD.approved_at IS NOT NULL) THEN
        IF NEW.file_asset_id IS DISTINCT FROM OLD.file_asset_id
           OR NEW.extracted_text IS DISTINCT FROM OLD.extracted_text THEN
            RAISE EXCEPTION 'document version % has been approved or sent and cannot be rewritten', OLD.id
                USING ERRCODE = 'check_constraint_violation';
        END IF;
    END IF;
    IF TG_OP = 'DELETE' AND OLD.sent_message_id IS NOT NULL THEN
        RAISE EXCEPTION 'document version % was sent to a customer and cannot be deleted', OLD.id
            USING ERRCODE = 'check_constraint_violation';
    END IF;
    RETURN NULL;
END;
$$;

CREATE TRIGGER document_versions_reject_rewrite
    BEFORE UPDATE OR DELETE ON document_versions
    FOR EACH ROW EXECUTE FUNCTION document_versions_are_immutable();
