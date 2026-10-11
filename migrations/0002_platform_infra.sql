-- 0002_platform_infra.sql
-- Owns: durable scheduling, crash-safe publication, duplicate-execution
-- protection and stored bytes.
--
-- These are infrastructure tables, but they are tenant-owned: a job must never
-- be claimed by the wrong organization's worker, and a dead-letter must be
-- attributable. Therefore all of them carry org_id.
--
-- No message broker exists here on purpose. jobs + outbox_events on PostgreSQL
-- give at-least-once execution with visible failure states, which is what the
-- product needs while the workload is one Postgres instance (see
-- docs/decisions/ADR-0004-jobs-and-workflow-execution.md).

CREATE TABLE jobs (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id              uuid        NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    -- Stable, code-known identifiers: 'email.sync', 'email.send',
    -- 'workflow.run_step', 'agent.run_inbound_message', 'retention.purge'.
    type                text        NOT NULL,
    payload             jsonb       NOT NULL DEFAULT '{}'::jsonb,
    -- Handlers must accept only the payload versions they know and fail loudly
    -- on the rest, so a worker deployed before a producer does not misread a
    -- changed shape.
    payload_version     integer     NOT NULL DEFAULT 1,
    status              text        NOT NULL DEFAULT 'pending'
                        CHECK (status IN ('pending','running','succeeded','failed','dead','cancelled')),
    -- When the job becomes claimable. Durable waiting is this column plus an
    -- index; there is no in-memory timer anywhere in this system.
    availability_time   timestamptz NOT NULL DEFAULT now(),
    attempts            integer     NOT NULL DEFAULT 0,
    max_attempts        integer     NOT NULL DEFAULT 5 CHECK (max_attempts BETWEEN 1 AND 50),
    -- Bounded concurrency per worker process, not per queue depth.
    priority            integer     NOT NULL DEFAULT 5 CHECK (priority BETWEEN 1 AND 9),
    lease_owner         text        NULL,
    lease_expires_at    timestamptz NULL,
    last_error          text        NULL,
    -- Second attempt after a send whose outcome is unknown must reconcile
    -- rather than repeat, so the reconciliation hint is stored explicitly.
    requires_reconcile  boolean     NOT NULL DEFAULT false,
    correlation_id      text        NULL,
    causation_id        text        NULL,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT jobs_type_not_blank CHECK (btrim(type) <> ''),
    CONSTRAINT jobs_lease_consistency CHECK (
        (status = 'running') = (lease_owner IS NOT NULL AND lease_expires_at IS NOT NULL)
    ),
    CONSTRAINT jobs_attempts_within_max CHECK (attempts <= max_attempts)
);

-- The claim query's access path: pending work that is due, cheapest first.
CREATE INDEX jobs_claim_idx ON jobs (priority, availability_time) WHERE status = 'pending';
-- Expired-lease recovery scans running rows whose lease has passed.
CREATE INDEX jobs_lease_expiry_idx ON jobs (lease_expires_at) WHERE status = 'running';
CREATE INDEX jobs_org_status_idx ON jobs (org_id, status, created_at DESC);

-- Duplicate-execution protection for scheduled work: two triggers of the same
-- event must not create two follow-ups for the same conversation.
CREATE TABLE job_dedupe_keys (
    job_id          uuid PRIMARY KEY REFERENCES jobs(id) ON DELETE CASCADE,
    org_id          uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    dedupe_key      text NOT NULL,
    created_at      timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT job_dedupe_keys_org_key UNIQUE (org_id, dedupe_key)
);

CREATE TRIGGER jobs_set_updated_at
    BEFORE UPDATE ON jobs
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE job_attempts (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    job_id          uuid        NOT NULL REFERENCES jobs(id) ON DELETE CASCADE,
    attempt_number  integer     NOT NULL CHECK (attempt_number > 0),
    worker_id       text        NOT NULL,
    started_at      timestamptz NOT NULL,
    finished_at     timestamptz NULL,
    outcome         text        NULL CHECK (outcome IN ('succeeded','retry','failed','timeout','panic')),
    error           text        NULL,
    duration_ms     integer     NULL CHECK (duration_ms IS NULL OR duration_ms >= 0),
    created_at      timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT job_attempts_job_number_key UNIQUE (job_id, attempt_number)
);

CREATE INDEX job_attempts_started_idx ON job_attempts (started_at DESC);

-- Transactional outbox: business writes and the events they cause commit
-- together, and publication is a separate durable step. published_at IS NULL
-- means "this definitely happened in the database and may not have reached
-- anything else yet" - the only honest representation available.
CREATE TABLE outbox_events (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id              uuid        NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    event_type          text        NOT NULL,
    schema_version      integer     NOT NULL DEFAULT 1,
    aggregate_type      text        NOT NULL,
    aggregate_id        uuid        NOT NULL,
    payload             jsonb       NOT NULL DEFAULT '{}'::jsonb,
    occurred_at         timestamptz NOT NULL DEFAULT now(),
    correlation_id      text        NULL,
    causation_id        text        NULL,
    status              text        NOT NULL DEFAULT 'pending'
                        CHECK (status IN ('pending','published','dead')),
    attempts            integer     NOT NULL DEFAULT 0,
    next_attempt_time   timestamptz NOT NULL DEFAULT now(),
    published_at        timestamptz NULL,
    last_error          text        NULL,
    created_at          timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT outbox_events_published_after_occurrence CHECK (
        published_at IS NULL OR published_at >= occurred_at
    )
);

CREATE INDEX outbox_events_pending_idx ON outbox_events (next_attempt_time) WHERE status = 'pending';
CREATE INDEX outbox_events_aggregate_idx ON outbox_events (org_id, aggregate_type, aggregate_id);

-- Cross-process duplicate protection for expensive or side-effecting calls
-- (provider sends, workflow triggers, webhook deliveries).
CREATE TABLE idempotency_records (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id          uuid        NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    scope           text        NOT NULL,
    key             text        NOT NULL,
    -- A repeated key with different parameters is a client bug or an attack,
    -- never a retry: it is rejected, not served from cache.
    request_hash    text        NOT NULL,
    status          text        NOT NULL DEFAULT 'in_progress'
                    CHECK (status IN ('in_progress','completed','failed')),
    result          jsonb       NULL,
    -- Rows are reclaimed by the retention job; they are not a permanent log.
    expires_at      timestamptz NOT NULL,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT idempotency_records_scope_key UNIQUE (org_id, scope, key)
);

CREATE INDEX idempotency_records_expiry_idx ON idempotency_records (expires_at);

CREATE TRIGGER idempotency_records_set_updated_at
    BEFORE UPDATE ON idempotency_records
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Bytes on disk or in object storage. Metadata lives here; the content lives
-- behind a tenant-scoped key and is never inlined into a message row.
CREATE TABLE file_assets (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id          uuid        NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    storage_driver  text        NOT NULL CHECK (storage_driver IN ('local','s3')),
    -- Key includes the org id; the storage layer refuses keys outside the
    -- caller's tenant prefix.
    storage_key     text        NOT NULL,
    original_name   text        NOT NULL,
    content_type    text        NOT NULL DEFAULT 'application/octet-stream',
    size_bytes      bigint      NOT NULL CHECK (size_bytes >= 0),
    sha256          text        NOT NULL CHECK (sha256 ~ '^[a-f0-9]{64}$'),
    status          text        NOT NULL DEFAULT 'available'
                    CHECK (status IN ('pending','available','failed','deleted')),
    -- Attachment and document text extraction is tracked here so a failure is
    -- visible instead of silently producing an empty knowledge item.
    extraction_status text      NOT NULL DEFAULT 'none'
                    CHECK (extraction_status IN ('none','pending','succeeded','failed','too_large','unsupported')),
    extraction_error  text      NULL,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT file_assets_storage_key UNIQUE (storage_key)
);

CREATE INDEX file_assets_org_sha_idx ON file_assets (org_id, sha256);

CREATE TRIGGER file_assets_set_updated_at
    BEFORE UPDATE ON file_assets
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
