-- 0008_agents_and_drafts.sql
-- Owns: assistant configuration, execution records and human-reviewed proposals.
--
-- agent_versions is immutable once published. A run pins a version, so editing
-- an assistant's instructions can never rewrite the explanation of something it
-- already sent.
--
-- allowed_tools is a permission list enforced by the backend before anything
-- executes. It is not a prompt hint: a tool absent from this list is invisible
-- to the model and refused by the runtime if the model hallucinates its name.
--
-- agent_run_steps is the answer to "why did this message get that reply". Each
-- model turn, tool call, permission decision and budget check is one row.

CREATE TABLE agents (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id              uuid        NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    name                text        NOT NULL,
    -- Presets are configurations over one runtime, not separate systems.
    preset              text        NOT NULL DEFAULT 'support_assistant'
                        CHECK (preset IN ('sales_assistant','support_assistant','operations_assistant','custom')),
    description         text        NOT NULL DEFAULT '',
    status              text        NOT NULL DEFAULT 'active'
                        CHECK (status IN ('draft','active','paused','archived')),
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT agents_name_org_key UNIQUE (org_id, name),
    CONSTRAINT agents_name_length CHECK (char_length(name) BETWEEN 1 AND 120)
);

CREATE TRIGGER agents_set_updated_at
    BEFORE UPDATE ON agents
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE agent_versions (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id              uuid        NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    agent_id            uuid        NOT NULL REFERENCES agents(id) ON DELETE CASCADE,
    version             integer     NOT NULL CHECK (version > 0),
    status              text        NOT NULL DEFAULT 'draft'
                        CHECK (status IN ('draft','published','retired')),
    model               text        NOT NULL,
    -- Operator-language mission ("answer questions about my photography
    -- packages using only my approved pricing..."). Combined with the runtime's
    -- own fixed policy preamble, which is not stored here and cannot be
    -- overwritten by it.
    instructions        text        NOT NULL DEFAULT '',
    tone                text        NOT NULL DEFAULT 'professional'
                        CHECK (tone IN ('professional','friendly','concise','formal')),
    -- Registry ids the assistant may use. Validated against the tool registry at
    -- publish time; an unknown id blocks publication.
    allowed_tools       text[]      NOT NULL DEFAULT ARRAY[]::text[],
    -- Which context the run assembles: knowledge kinds, history depth, whether
    -- attachments are read, whether customer history is included.
    context_profile     jsonb       NOT NULL DEFAULT '{}'::jsonb,
    -- Actions this assistant may perform at all, independent of autonomy mode.
    permission_profile  jsonb       NOT NULL DEFAULT '{}'::jsonb,
    -- Escalation situations described by the owner, matched to escalation
    -- reasons the runtime recognises.
    escalation_rules    jsonb       NOT NULL DEFAULT '[]'::jsonb,
    -- Explicit "never do this" list; enforced by the policy layer, not only the
    -- prompt, so it still holds when the model ignores it.
    prohibitions        text[]      NOT NULL DEFAULT ARRAY[]::text[],
    output_schema_version text      NOT NULL DEFAULT 'analysis.v1',
    max_output_tokens   integer     NOT NULL DEFAULT 1200 CHECK (max_output_tokens > 0),
    temperature         numeric(3,2) NOT NULL DEFAULT 0.20 CHECK (temperature >= 0 AND temperature <= 2),
    -- Loop ceilings for this assistant, capped by process configuration.
    max_iterations      integer     NOT NULL DEFAULT 6 CHECK (max_iterations BETWEEN 1 AND 24),
    max_tool_calls      integer     NOT NULL DEFAULT 15 CHECK (max_tool_calls BETWEEN 1 AND 100),
    token_budget        integer     NOT NULL DEFAULT 30000 CHECK (token_budget > 0),
    created_by          uuid        NULL REFERENCES users(id) ON DELETE SET NULL,
    published_at        timestamptz NULL,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT agent_versions_agent_version_key UNIQUE (agent_id, version),
    CONSTRAINT agent_versions_published_needs_time CHECK (
        status <> 'published' OR published_at IS NOT NULL
    ),
    -- An assistant that may do nothing at all is a misconfiguration, not a
    -- security feature: publication requires at least drafting capability.
    CONSTRAINT agent_versions_published_needs_tools CHECK (
        status <> 'published' OR array_length(allowed_tools, 1) > 0
    )
);

CREATE INDEX agent_versions_lookup_idx ON agent_versions (org_id, agent_id, status);

CREATE TRIGGER agent_versions_set_updated_at
    BEFORE UPDATE ON agent_versions
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE agent_runs (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id              uuid        NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    agent_version_id    uuid        NOT NULL REFERENCES agent_versions(id) ON DELETE RESTRICT,
    trigger_type        text        NOT NULL
                        CHECK (trigger_type IN ('inbound_message','workflow_step','manual_test','simulation','scheduled_followup')),
    trigger_id          uuid        NULL,
    conversation_id     uuid        NULL REFERENCES conversations(id) ON DELETE SET NULL,
    status              text        NOT NULL DEFAULT 'running'
                        CHECK (status IN ('running','completed','escalated','rejected_by_policy','budget_exhausted','failed','cancelled')),
    -- Escalation is a first-class outcome. A run that could not ground an
    -- answer must say which fact was missing instead of guessing.
    escalation_reason   text        NULL,
    missing_facts       text[]      NOT NULL DEFAULT ARRAY[]::text[],
    classification      text        NULL,
    category            text        NULL,
    -- Reported by the model, never sufficient on its own to authorize a send.
    confidence          numeric(4,3) NULL CHECK (confidence IS NULL OR (confidence >= 0 AND confidence <= 1)),
    iterations          integer     NOT NULL DEFAULT 0 CHECK (iterations >= 0),
    tool_calls          integer     NOT NULL DEFAULT 0 CHECK (tool_calls >= 0),
    input_tokens        integer     NOT NULL DEFAULT 0 CHECK (input_tokens >= 0),
    output_tokens       integer     NOT NULL DEFAULT 0 CHECK (output_tokens >= 0),
    -- Which ceiling ended the run, when a ceiling ended it.
    stop_reason         text        NULL CHECK (stop_reason IN (
                            'final_answer','max_iterations','max_tool_calls','token_budget',
                            'wall_clock','policy_denied','escalation','error','cancelled'
                        )),
    model               text        NOT NULL DEFAULT '',
    provider_request_ids text[]     NOT NULL DEFAULT ARRAY[]::text[],
    result              jsonb       NULL,
    error_class         text        NULL CHECK (error_class IN (
                            'timeout','rate_limited','provider_error','malformed_output',
                            'auth','budget','cancelled','internal'
                        )),
    error_detail        text        NULL,
    correlation_id      text        NULL,
    started_at          timestamptz NOT NULL DEFAULT now(),
    finished_at         timestamptz NULL,
    duration_ms         integer     NULL CHECK (duration_ms IS NULL OR duration_ms >= 0),
    CONSTRAINT agent_runs_finish_is_terminal CHECK (
        finished_at IS NULL OR status <> 'running'
    )
);

CREATE INDEX agent_runs_org_time_idx ON agent_runs (org_id, started_at DESC);
CREATE INDEX agent_runs_conversation_idx ON agent_runs (conversation_id, started_at DESC) WHERE conversation_id IS NOT NULL;
CREATE INDEX agent_runs_correlation_idx ON agent_runs (correlation_id) WHERE correlation_id IS NOT NULL;

-- The trace. input_summary and output_summary are bounded excerpts, never full
-- message bodies or raw provider payloads.
CREATE TABLE agent_run_steps (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id              uuid        NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    run_id              uuid        NOT NULL REFERENCES agent_runs(id) ON DELETE CASCADE,
    seq                 integer     NOT NULL CHECK (seq > 0),
    kind                text        NOT NULL
                        CHECK (kind IN ('model_turn','tool_proposal','tool_executed','tool_denied','policy_check','context_assembled','budget_check','final_answer')),
    name                text        NOT NULL DEFAULT '',
    tool                text        NULL,
    tool_args           jsonb       NULL,
    -- Result is truncated to the configured per-tool byte ceiling before it is
    -- persisted, so a 2 MB search result cannot become a 2 MB row.
    tool_result         jsonb       NULL,
    result_truncated    boolean     NOT NULL DEFAULT false,
    permission_decision text        NULL CHECK (permission_decision IN ('allowed','denied','requires_approval')),
    permission_reason   text        NULL,
    input_tokens        integer     NULL CHECK (input_tokens IS NULL OR input_tokens >= 0),
    output_tokens       integer     NULL CHECK (output_tokens IS NULL OR output_tokens >= 0),
    latency_ms          integer     NULL CHECK (latency_ms IS NULL OR latency_ms >= 0),
    provider_request_id text        NULL,
    error_class         text        NULL,
    error_detail        text        NULL,
    summary             text        NOT NULL DEFAULT '',
    created_at          timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT agent_run_steps_run_seq_key UNIQUE (run_id, seq)
);

CREATE INDEX agent_run_steps_run_idx ON agent_run_steps (run_id, seq);

-- A proposal a human can send. Drafts are not messages: nothing leaves the
-- system until a send is authorized, approved per policy and executed.
CREATE TABLE drafts (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id              uuid        NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    conversation_id     uuid        NOT NULL REFERENCES conversations(id) ON DELETE CASCADE,
    channel             text        NOT NULL CHECK (channel IN ('email','whatsapp')),
    kind                text        NOT NULL DEFAULT 'reply'
                        CHECK (kind IN ('reply','new_message','document_change')),
    -- proposed: agent produced it, not yet reviewed
    -- pending_approval: policy requires an approval record
    -- approved: a human agreed to these exact parameters
    -- edited: a human changed it, which invalidates any prior approval
    -- rejected / sent / cancelled / stale (context moved on)
    status              text        NOT NULL DEFAULT 'proposed'
                        CHECK (status IN ('proposed','pending_approval','approved','edited','rejected','sent','cancelled','stale')),
    subject             text        NOT NULL DEFAULT '',
    body_text           text        NOT NULL,
    body_html           text        NULL,
    recipients          jsonb       NOT NULL DEFAULT '{}'::jsonb,
    source              text        NOT NULL DEFAULT 'agent'
                        CHECK (source IN ('agent','human','agent_edited_by_human')),
    agent_run_id        uuid        NULL REFERENCES agent_runs(id) ON DELETE SET NULL,
    workflow_step_run_id uuid       NULL,
    category            text        NULL,
    confidence          numeric(4,3) NULL CHECK (confidence IS NULL OR (confidence >= 0 AND confidence <= 1)),
    -- Why the assistant wrote it this way, in one or two sentences, shown in the
    -- UI next to the draft rather than hidden in a trace.
    rationale           text        NOT NULL DEFAULT '',
    unanswered_questions text[]     NOT NULL DEFAULT ARRAY[]::text[],
    created_by          uuid        NULL REFERENCES users(id) ON DELETE SET NULL,
    reviewed_by         uuid        NULL REFERENCES users(id) ON DELETE SET NULL,
    reviewed_at         timestamptz NULL,
    rejection_reason    text        NULL,
    sent_message_id     uuid        NULL REFERENCES messages(id) ON DELETE SET NULL,
    -- Content digest, so an approval can be revalidated against the exact bytes
    -- that were approved.
    content_hash        text        NOT NULL CHECK (content_hash ~ '^[a-f0-9]{64}$'),
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT drafts_body_not_blank CHECK (btrim(body_text) <> ''),
    CONSTRAINT drafts_review_needs_human CHECK (
        status NOT IN ('approved','rejected') OR (reviewed_by IS NOT NULL AND reviewed_at IS NOT NULL)
    ),
    CONSTRAINT drafts_sent_needs_message CHECK (
        status <> 'sent' OR sent_message_id IS NOT NULL
    )
);

CREATE INDEX drafts_queue_idx ON drafts (org_id, status, created_at DESC);
CREATE INDEX drafts_conversation_idx ON drafts (conversation_id, created_at DESC);

CREATE TRIGGER drafts_set_updated_at
    BEFORE UPDATE ON drafts
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
