-- workflow_runs.trace has always been written as an object
-- ({branch, conditions, actions, transaction_rolled_back}) while 0029 required
-- an array, so every live run and every failure record violated the check and
-- no automation run was ever stored. Align the constraint with the data model.
ALTER TABLE workflow_runs DROP CONSTRAINT workflow_runs_trace_check;
UPDATE workflow_runs SET trace = jsonb_build_object('actions', trace) WHERE jsonb_typeof(trace) = 'array';
ALTER TABLE workflow_runs ALTER COLUMN trace SET DEFAULT '{}'::jsonb;
ALTER TABLE workflow_runs ADD CONSTRAINT workflow_runs_trace_check CHECK (jsonb_typeof(trace) = 'object');
