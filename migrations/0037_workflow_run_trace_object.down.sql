ALTER TABLE workflow_runs DROP CONSTRAINT workflow_runs_trace_check;
UPDATE workflow_runs SET trace = COALESCE(trace->'actions', '[]'::jsonb);
ALTER TABLE workflow_runs ALTER COLUMN trace SET DEFAULT '[]'::jsonb;
ALTER TABLE workflow_runs ADD CONSTRAINT workflow_runs_trace_check CHECK (jsonb_typeof(trace) = 'array');
