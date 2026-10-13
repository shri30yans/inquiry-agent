ALTER TABLE conversation_escalations DROP COLUMN workflow_run_id;
ALTER TABLE conversation_assignment_events DROP CONSTRAINT conversation_assignment_events_source_check;
ALTER TABLE conversation_assignment_events ADD CONSTRAINT conversation_assignment_events_source_check
    CHECK (source IN ('manual','escalation'));
DROP TRIGGER workflow_versions_immutable ON workflow_versions;
DROP FUNCTION workflow_versions_protect_published();
DROP TABLE workflow_runs;
DROP TRIGGER workflow_versions_set_updated_at ON workflow_versions;
DROP TRIGGER workflows_set_updated_at ON workflows;
ALTER TABLE workflows DROP CONSTRAINT workflows_current_version_fkey;
ALTER TABLE workflows DROP CONSTRAINT workflows_active_version_check;
DROP TABLE workflow_versions;
DROP TABLE workflows;
