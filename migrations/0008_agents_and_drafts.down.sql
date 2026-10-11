-- 0008_agents_and_drafts.down.sql
DROP TRIGGER IF EXISTS drafts_set_updated_at ON drafts;
DROP TABLE IF EXISTS drafts;
DROP TABLE IF EXISTS agent_run_steps;
DROP TABLE IF EXISTS agent_runs;
DROP TRIGGER IF EXISTS agent_versions_set_updated_at ON agent_versions;
DROP TABLE IF EXISTS agent_versions;
DROP TRIGGER IF EXISTS agents_set_updated_at ON agents;
DROP TABLE IF EXISTS agents;
