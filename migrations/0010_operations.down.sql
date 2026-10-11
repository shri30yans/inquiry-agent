-- 0010_operations.down.sql
DROP TABLE IF EXISTS task_events;
DROP TRIGGER IF EXISTS tasks_set_updated_at ON tasks;
DROP TABLE IF EXISTS tasks;
DROP TABLE IF EXISTS issue_events;
DROP TRIGGER IF EXISTS issues_set_updated_at ON issues;
DROP TABLE IF EXISTS issues;
DROP TABLE IF EXISTS lead_events;
DROP TRIGGER IF EXISTS leads_set_updated_at ON leads;
DROP TABLE IF EXISTS leads;
