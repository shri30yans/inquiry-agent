-- 0006_autonomy_and_approvals.down.sql
DROP TRIGGER IF EXISTS approvals_set_updated_at ON approvals;
DROP TABLE IF EXISTS approvals;
DROP TRIGGER IF EXISTS autonomy_policies_set_updated_at ON autonomy_policies;
DROP TABLE IF EXISTS autonomy_policies;
