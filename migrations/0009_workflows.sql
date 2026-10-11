-- 0009_workflows.sql
-- Owns: declarative workflow definitions, immutable published versions, and the
-- durable execution record of a run.
--
-- definition is JSONB whose shape is validated by internal/workflows, not by a
-- database constraint, because the rules are graph rules (every branch labeled,
-- no orphan node, no cycle except explicit retry edges, every tool id registered
-- and permitted) and a CHECK clause would be an unreadable imitation of the
-- validator. The validator is the single source of truth and is the thing the
-- tests exercise.
--
-- A run pins workflow_version_id. Publishing a new version never changes an
-- in-flight run, and editing a draft version never changes a published one.
--
-- Waiting is a row plus a timestamp, never a goroutine: workflow_runs.wait_until
-- and jobs.availability_time are what make a two-day follow-up survive a
-- restart.

CREATE TABLE workflows (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id              uuid        NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    name                text        NOT NULL,
    description         text        NOT NULL DEFAULT '',
    status              text        NOT NULL DEFAULT 'draft'
                        CHECK (status IN ('draft','active','paused','archived')),
    -- Denormalized from the current published version so the dashboard and the
    -- trigger matcher do not have to join through versions on every inbound
    -- message.
    trigger_kind        text        NULL,
    current_version_id  uuid        NULL,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT workflows_name_org_key UNIQUE (org_id, name),
    CONSTRAINT workflows_name_length CHECK (char_length(name) BETWEEN 1 AND 140)
);

CREATE TRIGGER workflows_set_updated_at
    BEFORE UPDATE ON workflows
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE workflow_versions (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id              uuid        NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    workflow_id         uuid        NOT NULL REFERENCES workflows(id) ON DELETE CASCADE,
    version             integer     NOT NULL CHECK (version > 0),
    status              text        NOT NULL DEFAULT 'draft'
                        CHECK (status IN ('draft','published','retired')),
    definition_schema_version text  NOT NULL DEFAULT 'workflow.v1',
    definition          jsonb       NOT NULL,
    -- SHA-256 of canonical definition. Displayed to the approver and stored on
    -- the run, so "which graph did it actually execute" is answerable forever.
    checksum            text        NOT NULL CHECK (checksum ~ '^[a-f0-9]{64}$'),
    -- Plain-language explanation generated at authoring time and reviewed by the
    -- owner. It is documentation, and the runtime does not read it.
    explanation         text        NOT NULL DEFAULT '',
    -- Autonomy mode this workflow runs under, chosen by the owner at publication.
    autonomy_mode       text        NOT NULL DEFAULT 'draft'
                        CHECK (autonomy_mode IN ('draft','approved_categories','bounded_autonomy')),
    published_at        timestamptz NULL,
    published_by        uuid        NULL REFERENCES users(id) ON DELETE SET NULL,
    notes               text        NOT NULL DEFAULT '',
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT workflow_versions_workflow_version_key UNIQUE (workflow_id, version),
    CONSTRAINT workflow_versions_published_needs_author CHECK (
        status <> 'published' OR (published_at IS NOT NULL AND published_by IS NOT NULL)
    ),
    -- A published definition is immutable. Enforced by trigger below, because
    -- UPDATE ... WHERE status='draft' is a convention someone will forget.
    CONSTRAINT workflow_versions_definition_is_object CHECK (
        jsonb_typeof(definition) = 'object'
    )
);

CREATE INDEX workflow_versions_lookup_idx ON workflow_versions (org_id, workflow_id, status);

CREATE OR REPLACE FUNCTION workflow_versions_are_immutable() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'UPDATE' AND OLD.status = 'published' AND NEW.status = 'published' THEN
        IF NEW.definition IS DISTINCT FROM OLD.definition THEN
            RAISE EXCEPTION 'published workflow version % is immutable; create a new version', OLD.id
                USING ERRCODE = 'check_constraint_violation';
        END IF;
    END IF;
    IF TG_OP = 'DELETE' AND OLD.status = 'published' THEN
        RAISE EXCEPTION 'published workflow version % cannot be deleted; retire it instead', OLD.id
            USING ERRCODE = 'check_constraint_violation';
    END IF;
    RETURN NULL;
END;
$$;

CREATE TRIGGER workflow_versions_reject_definition_edit
    BEFORE UPDATE OR DELETE ON workflow_versions
    FOR EACH ROW EXECUTE FUNCTION workflow_versions_are_immutable();

CREATE TRIGGER workflow_versions_set_updated_at
    BEFORE UPDATE ON workflow_versions
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE workflow_runs (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id              uuid        NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    workflow_version_id uuid        NOT NULL REFERENCES workflow_versions(id) ON DELETE RESTRICT,
    workflow_id         uuid        NOT NULL REFERENCES workflows(id) ON DELETE CASCADE,
    status              text        NOT NULL DEFAULT 'queued'
                        CHECK (status IN ('queued','running','waiting','completed','failed','cancelled','escalated','requires_approval')),
    trigger_kind        text        NOT NULL,
    -- The event that started it: a message id, a timer fire, a manual test.
    trigger_id          uuid        NULL,
    conversation_id     uuid        NULL REFERENCES conversations(id) ON DELETE SET NULL,
    customer_id         uuid        NULL REFERENCES customers(id) ON DELETE SET NULL,
    -- Read-only view of the graph this run executes, kept so a trace can be
    -- rendered without re-deriving it from the version row after retirement.
    definition_snapshot  jsonb      NOT NULL,
    variables           jsonb       NOT NULL DEFAULT '{}'::jsonb,
    -- Durable wait. The engine sets this and stops; a scheduled job resumes it.
    wait_until          timestamptz NULL,
    wait_reason         text        NULL,
    waiting_step_key    text        NULL,
    current_step_key    text        NULL,
    -- Idempotency: one trigger event must not start two runs, even if the
    -- webhook is delivered twice.
    idempotency_key     text        NULL,
    error_class         text        NULL,
    error_detail        text        NULL,
    correlation_id      text        NULL,
    started_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    finished_at         timestamptz NULL,
    CONSTRAINT workflow_runs_idempotency_key UNIQUE (org_id, idempotency_key),
    CONSTRAINT workflow_runs_wait_state_consistent CHECK (
        (status = 'waiting') = (wait_until IS NOT NULL)
    ),
    CONSTRAINT workflow_runs_finish_is_terminal CHECK (
        finished_at IS NULL OR status IN ('completed','failed','cancelled')
    )
);

CREATE INDEX workflow_runs_resume_idx ON workflow_runs (wait_until) WHERE status = 'waiting';
CREATE INDEX workflow_runs_org_time_idx ON workflow_runs (org_id, started_at DESC);
CREATE INDEX workflow_runs_conversation_idx ON workflow_runs (conversation_id, started_at DESC) WHERE conversation_id IS NOT NULL;

CREATE TRIGGER workflow_runs_set_updated_at
    BEFORE UPDATE ON workflow_runs
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE workflow_step_runs (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id              uuid        NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    run_id              uuid        NOT NULL REFERENCES workflow_runs(id) ON DELETE CASCADE,
    -- Node id from the definition, not a positional index: a step's identity
    -- must survive graph edits and re-entry.
    step_key            text        NOT NULL,
    node_type           text        NOT NULL,
    status              text        NOT NULL DEFAULT 'pending'
                        CHECK (status IN ('pending','running','succeeded','failed','skipped','waiting','denied','cancelled')),
    attempt             integer     NOT NULL DEFAULT 1 CHECK (attempt > 0),
    -- Which branch was chosen, when this step decided one.
    branch              text        NULL,
    input               jsonb       NULL,
    output              jsonb       NULL,
    side_effect_class    text       NULL CHECK (side_effect_class IN ('none','read','write','external_send','spend')),
    approval_id         uuid        NULL REFERENCES approvals(id) ON DELETE SET NULL,
    -- A send whose result is unknown stays unknown until reconciliation.
    outcome_certainty   text        NULL CHECK (outcome_certainty IN ('certain','uncertain','reconciled')),
    error_class         text        NULL,
    error_detail        text        NULL,
    started_at          timestamptz NULL,
    finished_at         timestamptz NULL,
    duration_ms         integer     NULL CHECK (duration_ms IS NULL OR duration_ms >= 0),
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT workflow_step_runs_run_step_attempt_key UNIQUE (run_id, step_key, attempt)
);

CREATE INDEX workflow_step_runs_run_idx ON workflow_step_runs (run_id, created_at);

CREATE TRIGGER workflow_step_runs_set_updated_at
    BEFORE UPDATE ON workflow_step_runs
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Link runs to the job that carries them, so "what happens if this job is
-- retried" has an answer in data rather than in a developer's memory.
CREATE TABLE workflow_run_jobs (
    run_id          uuid NOT NULL REFERENCES workflow_runs(id) ON DELETE CASCADE,
    job_id          uuid NOT NULL REFERENCES jobs(id) ON DELETE CASCADE,
    purpose         text NOT NULL CHECK (purpose IN ('advance','resume_wait','retry_step','cancel')),
    created_at      timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (run_id, job_id)
);

-- workflows.current_version_id is a foreign key that could not be declared at
-- table creation because workflow_versions did not exist yet. NOT VALID keeps
-- the scan off the critical path; validation happens in the same transaction.
ALTER TABLE workflows
    ADD CONSTRAINT workflows_current_version_fk
    FOREIGN KEY (current_version_id) REFERENCES workflow_versions(id) ON DELETE SET NULL NOT VALID;
ALTER TABLE workflows VALIDATE CONSTRAINT workflows_current_version_fk;

-- Drafts and messages reference runs created in 0008; same forward-reference
-- story.
ALTER TABLE messages
    ADD CONSTRAINT messages_agent_run_fk
    FOREIGN KEY (agent_run_id) REFERENCES agent_runs(id) ON DELETE SET NULL NOT VALID;
ALTER TABLE messages VALIDATE CONSTRAINT messages_agent_run_fk;

ALTER TABLE messages
    ADD CONSTRAINT messages_workflow_step_run_fk
    FOREIGN KEY (workflow_step_run_id) REFERENCES workflow_step_runs(id) ON DELETE SET NULL NOT VALID;
ALTER TABLE messages VALIDATE CONSTRAINT messages_workflow_step_run_fk;

ALTER TABLE drafts
    ADD CONSTRAINT drafts_workflow_step_run_fk
    FOREIGN KEY (workflow_step_run_id) REFERENCES workflow_step_runs(id) ON DELETE SET NULL NOT VALID;
ALTER TABLE drafts VALIDATE CONSTRAINT drafts_workflow_step_run_fk;

ALTER TABLE approvals
    ADD CONSTRAINT approvals_workflow_version_fk
    FOREIGN KEY (workflow_version_id) REFERENCES workflow_versions(id) ON DELETE SET NULL NOT VALID;
ALTER TABLE approvals VALIDATE CONSTRAINT approvals_workflow_version_fk;

ALTER TABLE approvals
    ADD CONSTRAINT approvals_workflow_run_fk
    FOREIGN KEY (workflow_run_id) REFERENCES workflow_runs(id) ON DELETE CASCADE NOT VALID;
ALTER TABLE approvals VALIDATE CONSTRAINT approvals_workflow_run_fk;

ALTER TABLE approvals
    ADD CONSTRAINT approvals_requested_by_run_fk
    FOREIGN KEY (requested_by_run_id) REFERENCES agent_runs(id) ON DELETE SET NULL NOT VALID;
ALTER TABLE approvals VALIDATE CONSTRAINT approvals_requested_by_run_fk;

-- agent_runs.trigger_id stays unconstrained on purpose: it points at a message,
-- a step run or a test fixture depending on trigger_type, and a fake FK that
-- only sometimes applies is worse than none. The runtime resolves it through an
-- explicit switch instead.
