CREATE TABLE workflows (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id              uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    name                text NOT NULL CHECK (char_length(trim(name)) BETWEEN 1 AND 140),
    description         text NOT NULL DEFAULT '' CHECK (char_length(description) <= 2000),
    status              text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','active','paused','archived')),
    current_version_id  uuid NULL,
    created_by          uuid NULL REFERENCES users(id) ON DELETE SET NULL,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT workflows_name_org_key UNIQUE (org_id,name),
    CONSTRAINT workflows_id_org_key UNIQUE (id,org_id)
);

CREATE TABLE workflow_versions (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id              uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    workflow_id         uuid NOT NULL,
    version             integer NOT NULL CHECK (version > 0),
    definition_schema   text NOT NULL DEFAULT 'inbound.v1' CHECK (definition_schema='inbound.v1'),
    definition          jsonb NOT NULL CHECK (jsonb_typeof(definition)='object'),
    checksum            text NOT NULL CHECK (checksum ~ '^[a-f0-9]{64}$'),
    status              text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','published','retired')),
    created_by          uuid NULL REFERENCES users(id) ON DELETE SET NULL,
    published_by        uuid NULL REFERENCES users(id) ON DELETE SET NULL,
    published_at        timestamptz NULL,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT workflow_versions_workflow_org_fkey
        FOREIGN KEY (workflow_id,org_id) REFERENCES workflows(id,org_id) ON DELETE CASCADE,
    CONSTRAINT workflow_versions_sequence_key UNIQUE (workflow_id,version),
    CONSTRAINT workflow_versions_id_org_key UNIQUE (id,org_id),
    CONSTRAINT workflow_versions_publish_check CHECK (
        (status IN ('published','retired')) = (published_by IS NOT NULL AND published_at IS NOT NULL)
    )
);

ALTER TABLE workflows ADD CONSTRAINT workflows_current_version_fkey
    FOREIGN KEY (current_version_id,org_id) REFERENCES workflow_versions(id,org_id) ON DELETE SET NULL (current_version_id);
ALTER TABLE workflows ADD CONSTRAINT workflows_active_version_check
    CHECK (status NOT IN ('active','paused') OR current_version_id IS NOT NULL);

CREATE TABLE workflow_runs (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id              uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    workflow_id         uuid NOT NULL,
    workflow_version_id uuid NOT NULL,
    source_message_id   uuid NULL,
    conversation_id     uuid NULL,
    mode                text NOT NULL CHECK (mode IN ('test','live')),
    status              text NOT NULL CHECK (status IN ('skipped','completed','failed')),
    definition_snapshot jsonb NOT NULL CHECK (jsonb_typeof(definition_snapshot)='object'),
    input_snapshot      jsonb NOT NULL CHECK (jsonb_typeof(input_snapshot)='object'),
    trace               jsonb NOT NULL DEFAULT '[]'::jsonb CHECK (jsonb_typeof(trace)='array'),
    error_detail        text NULL,
    started_at          timestamptz NOT NULL DEFAULT now(),
    finished_at         timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT workflow_runs_workflow_org_fkey FOREIGN KEY (workflow_id,org_id)
        REFERENCES workflows(id,org_id) ON DELETE CASCADE,
    CONSTRAINT workflow_runs_version_org_fkey FOREIGN KEY (workflow_version_id,org_id)
        REFERENCES workflow_versions(id,org_id) ON DELETE CASCADE,
    CONSTRAINT workflow_runs_message_org_fkey FOREIGN KEY (source_message_id,org_id)
        REFERENCES messages(id,org_id) ON DELETE CASCADE,
    CONSTRAINT workflow_runs_conversation_org_fkey FOREIGN KEY (conversation_id,org_id)
        REFERENCES conversations(id,org_id) ON DELETE SET NULL (conversation_id)
);

CREATE UNIQUE INDEX workflow_runs_message_once_idx ON workflow_runs (org_id,workflow_id,source_message_id)
    WHERE source_message_id IS NOT NULL AND mode='live';
CREATE INDEX workflow_runs_history_idx ON workflow_runs (org_id,workflow_id,started_at DESC);
CREATE INDEX workflow_versions_workflow_idx ON workflow_versions (org_id,workflow_id,version DESC);

CREATE TRIGGER workflows_set_updated_at BEFORE UPDATE ON workflows
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER workflow_versions_set_updated_at BEFORE UPDATE ON workflow_versions
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE OR REPLACE FUNCTION workflow_versions_protect_published() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP='UPDATE' AND OLD.status IN ('published','retired') THEN
        IF OLD.status='retired' OR NEW.status NOT IN ('published','retired') OR NEW.definition IS DISTINCT FROM OLD.definition OR NEW.checksum IS DISTINCT FROM OLD.checksum OR NEW.version IS DISTINCT FROM OLD.version OR NEW.workflow_id IS DISTINCT FROM OLD.workflow_id OR NEW.published_by IS DISTINCT FROM OLD.published_by OR NEW.published_at IS DISTINCT FROM OLD.published_at THEN
            RAISE EXCEPTION 'published workflow version % is immutable',OLD.id
                USING ERRCODE='check_violation';
        END IF;
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER workflow_versions_immutable BEFORE UPDATE OR DELETE ON workflow_versions
    FOR EACH ROW EXECUTE FUNCTION workflow_versions_protect_published();

ALTER TABLE conversation_assignment_events DROP CONSTRAINT conversation_assignment_events_source_check;
ALTER TABLE conversation_assignment_events ADD CONSTRAINT conversation_assignment_events_source_check
    CHECK (source IN ('manual','escalation','automation'));
ALTER TABLE conversation_escalations ADD COLUMN workflow_run_id uuid NULL
    REFERENCES workflow_runs(id) ON DELETE SET NULL;
