-- 0009_workflows.down.sql
-- Reverse order of the added foreign keys, then the tables they protect.
ALTER TABLE approvals DROP CONSTRAINT IF EXISTS approvals_requested_by_run_fk;
ALTER TABLE approvals DROP CONSTRAINT IF EXISTS approvals_workflow_run_fk;
ALTER TABLE approvals DROP CONSTRAINT IF EXISTS approvals_workflow_version_fk;
ALTER TABLE drafts DROP CONSTRAINT IF EXISTS drafts_workflow_step_run_fk;
ALTER TABLE messages DROP CONSTRAINT IF EXISTS messages_workflow_step_run_fk;
ALTER TABLE messages DROP CONSTRAINT IF EXISTS messages_agent_run_fk;
ALTER TABLE workflows DROP CONSTRAINT IF EXISTS workflows_current_version_fk;

DROP TABLE IF EXISTS workflow_run_jobs;
DROP TRIGGER IF EXISTS workflow_step_runs_set_updated_at ON workflow_step_runs;
DROP TABLE IF EXISTS workflow_step_runs;
DROP TRIGGER IF EXISTS workflow_runs_set_updated_at ON workflow_runs;
DROP TABLE IF EXISTS workflow_runs;
DROP TRIGGER IF EXISTS workflow_versions_set_updated_at ON workflow_versions;
DROP TRIGGER IF EXISTS workflow_versions_reject_definition_edit ON workflow_versions;
DROP FUNCTION IF EXISTS workflow_versions_are_immutable();
DROP TABLE IF EXISTS workflow_versions;
DROP TRIGGER IF EXISTS workflows_set_updated_at ON workflows;
DROP TABLE IF EXISTS workflows;
