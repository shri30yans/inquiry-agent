-- Remove product foundations that have no runtime implementation. The migration
-- refuses to run when any retired table contains rows so an installation with
-- legacy data can export it before the schema is removed. Migration files 0001-
-- 0014 remain unchanged because deployed databases verify their checksums.
DO $$
DECLARE
    table_name text;
    has_rows boolean;
    populated text[] := ARRAY[]::text[];
BEGIN
    FOREACH table_name IN ARRAY ARRAY[
        'jobs', 'job_dedupe_keys', 'job_attempts', 'outbox_events',
        'idempotency_records', 'file_assets', 'message_attachments',
        'conversation_assignments', 'conversation_notes',
        'autonomy_policies', 'approvals', 'knowledge_sources',
        'knowledge_items', 'knowledge_citations', 'agents', 'agent_versions',
        'agent_runs', 'agent_run_steps', 'workflows', 'workflow_versions',
        'workflow_runs', 'workflow_step_runs', 'workflow_run_jobs', 'leads',
        'lead_events', 'issues', 'issue_events', 'tasks', 'task_events',
        'documents', 'document_versions'
    ] LOOP
        EXECUTE format('SELECT EXISTS (SELECT 1 FROM public.%I)', table_name)
            INTO has_rows;
        IF has_rows THEN
            populated := array_append(populated, table_name);
        END IF;
    END LOOP;

    IF cardinality(populated) > 0 THEN
        RAISE EXCEPTION 'legacy cleanup refused: export or remove data from retired tables first: %',
            array_to_string(populated, ', ');
    END IF;
END;
$$;

-- Preserve drafts as the assistant's review queue; remove only references to
-- the unused agent and workflow runtimes.
ALTER TABLE messages
    DROP COLUMN IF EXISTS agent_run_id,
    DROP COLUMN IF EXISTS workflow_step_run_id;
ALTER TABLE drafts
    DROP COLUMN IF EXISTS agent_run_id,
    DROP COLUMN IF EXISTS workflow_step_run_id;
ALTER TABLE documents
    DROP CONSTRAINT documents_current_version_fk;
ALTER TABLE workflows
    DROP CONSTRAINT workflows_current_version_fk;

DROP TABLE document_versions;
DROP TABLE documents;
DROP TABLE task_events;
DROP TABLE tasks;
DROP TABLE issue_events;
DROP TABLE issues;
DROP TABLE lead_events;
DROP TABLE leads;
DROP TABLE workflow_run_jobs;
DROP TABLE workflow_step_runs;
DROP TABLE approvals;
DROP TABLE workflow_runs;
DROP TABLE workflow_versions;
DROP TABLE workflows;
DROP TABLE knowledge_citations;
DROP TABLE knowledge_items;
DROP TABLE knowledge_sources;
DROP TABLE agent_run_steps;
DROP TABLE agent_runs;
DROP TABLE agent_versions;
DROP TABLE agents;
DROP TABLE autonomy_policies;
DROP TABLE message_attachments;
DROP TABLE conversation_assignments;
DROP TABLE conversation_notes;
DROP TABLE job_attempts;
DROP TABLE job_dedupe_keys;
DROP TABLE jobs;
DROP TABLE outbox_events;
DROP TABLE idempotency_records;
DROP TABLE file_assets;

DROP FUNCTION document_versions_are_immutable();
DROP FUNCTION workflow_versions_are_immutable();
DROP FUNCTION knowledge_items_build_search_vector();
