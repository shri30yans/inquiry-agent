DELETE FROM workflow_runs WHERE mode='retry';

DROP INDEX workflow_runs_retry_parent_once_idx;
ALTER TABLE workflow_runs
    DROP CONSTRAINT workflow_runs_retry_metadata_check,
    DROP CONSTRAINT workflow_runs_retry_parent_org_fkey,
    DROP CONSTRAINT workflow_runs_id_org_key,
    DROP COLUMN retried_by_user_id,
    DROP COLUMN retry_of_run_id,
    DROP CONSTRAINT workflow_runs_mode_check,
    DROP CONSTRAINT workflow_runs_status_check,
    ADD CONSTRAINT workflow_runs_mode_check CHECK (mode IN ('test','live')),
    ADD CONSTRAINT workflow_runs_status_check CHECK (status IN ('skipped','completed','failed'));
