-- 0002_platform_infra.down.sql
DROP TRIGGER IF EXISTS idempotency_records_set_updated_at ON idempotency_records;
DROP TABLE IF EXISTS file_assets;
DROP TABLE IF EXISTS idempotency_records;
DROP TABLE IF EXISTS outbox_events;
DROP TABLE IF EXISTS job_attempts;
DROP TABLE IF EXISTS job_dedupe_keys;
DROP TRIGGER IF EXISTS jobs_set_updated_at ON jobs;
DROP TABLE IF EXISTS jobs;
