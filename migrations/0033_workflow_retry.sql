ALTER TABLE workflow_runs
    DROP CONSTRAINT workflow_runs_mode_check,
    DROP CONSTRAINT workflow_runs_status_check,
    ADD CONSTRAINT workflow_runs_mode_check CHECK (mode IN ('test','live','retry')),
    ADD CONSTRAINT workflow_runs_status_check CHECK (status IN ('skipped','completed','failed','running')),
    ADD CONSTRAINT workflow_runs_id_org_key UNIQUE (id,org_id),
    ADD COLUMN retry_of_run_id uuid NULL,
    ADD COLUMN retried_by_user_id uuid NULL REFERENCES users(id) ON DELETE SET NULL,
    ADD CONSTRAINT workflow_runs_retry_parent_org_fkey
        FOREIGN KEY (retry_of_run_id,org_id)
        REFERENCES workflow_runs(id,org_id) ON DELETE CASCADE,
    ADD CONSTRAINT workflow_runs_retry_metadata_check
        CHECK ((mode='retry' AND retry_of_run_id IS NOT NULL) OR (mode<>'retry' AND retry_of_run_id IS NULL));

CREATE UNIQUE INDEX workflow_runs_retry_parent_once_idx
    ON workflow_runs (retry_of_run_id)
    WHERE retry_of_run_id IS NOT NULL;
