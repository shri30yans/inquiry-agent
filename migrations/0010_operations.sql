-- 0010_operations.sql
-- Owns: leads, issues and tasks - three genuinely different things that inbox
-- products habitually collapse into one "ticket" table, which is why their
-- reporting and automation then disagree with each other.
--
--   lead   = a potential piece of business. It has a stage and an outcome.
--   issue  = something is wrong and work is required. It has a priority and a
--            resolution.
--   task   = one discrete action somebody owes. It has a due date and a
--            completion.
--
-- Each has an event table rather than a mutable history jsonb column, so "what
-- happened and when" is queryable and cannot be silently overwritten.

CREATE TABLE leads (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id              uuid        NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    customer_id         uuid        NULL REFERENCES customers(id) ON DELETE SET NULL,
    conversation_id     uuid        NULL REFERENCES conversations(id) ON DELETE SET NULL,
    -- The account it arrived through, kept for source attribution when the
    -- conversation is archived.
    account_id          uuid        NULL REFERENCES channel_accounts(id) ON DELETE SET NULL,
    channel             text        NOT NULL DEFAULT 'email' CHECK (channel IN ('email','whatsapp','manual','import')),
    title               text        NOT NULL,
    -- What the business owner needs to know at a glance.
    summary             text        NOT NULL DEFAULT '',
    stage               text        NOT NULL DEFAULT 'new'
                        CHECK (stage IN ('new','contacted','qualified','proposal','won','lost','nurture','disqualified')),
    -- Which required facts are still missing, e.g. event_date, location,
    -- guest_count. Automation is allowed to ask for these, not invent them.
    missing_information text[]      NOT NULL DEFAULT ARRAY[]::text[],
    required_information jsonb      NOT NULL DEFAULT '[]'::jsonb,
    owner_user_id       uuid        NULL REFERENCES users(id) ON DELETE SET NULL,
    -- Attribution, not marketing fiction: which workflow or assistant produced
    -- this lead and from which message.
    source_type         text        NOT NULL DEFAULT 'inbound_message'
                        CHECK (source_type IN ('inbound_message','manual','workflow','agent','import')),
    source_id           uuid        NULL,
    -- Model-produced quality signal. Displayed, never used as an authorization.
    agent_score         numeric(4,3) NULL CHECK (agent_score IS NULL OR (agent_score >= 0 AND agent_score <= 1)),
    estimated_value     numeric(14,2) NULL CHECK (estimated_value IS NULL OR estimated_value >= 0),
    currency            text        NULL CHECK (currency IS NULL OR currency ~ '^[A-Z]{3}$'),
    next_action         text        NULL,
    follow_up_at        timestamptz NULL,
    last_contact_at     timestamptz NULL,
    closed_at           timestamptz NULL,
    lost_reason         text        NULL,
    -- Prevents one inbound question from becoming three leads when a customer
    -- sends follow-ups; computed by the lead module, enforced here.
    dedupe_key          text        NULL,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT leads_title_length CHECK (char_length(title) BETWEEN 1 AND 200),
    CONSTRAINT leads_dedupe_key_unique UNIQUE (org_id, dedupe_key),
    CONSTRAINT leads_close_is_terminal CHECK (
        (stage IN ('won','lost','disqualified')) = (closed_at IS NOT NULL)
    ),
    CONSTRAINT leads_closed_needs_reason CHECK (
        stage <> 'lost' OR lost_reason IS NOT NULL
    )
);

CREATE INDEX leads_queue_idx ON leads (org_id, stage, follow_up_at);
CREATE INDEX leads_owner_idx ON leads (org_id, owner_user_id, updated_at DESC);
CREATE INDEX leads_followup_idx ON leads (follow_up_at) WHERE follow_up_at IS NOT NULL AND closed_at IS NULL;

CREATE TRIGGER leads_set_updated_at
    BEFORE UPDATE ON leads
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE lead_events (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id              uuid        NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    lead_id             uuid        NOT NULL REFERENCES leads(id) ON DELETE CASCADE,
    kind                text        NOT NULL,
    actor_type          text        NOT NULL CHECK (actor_type IN ('user','agent','workflow','system')),
    actor_id            text        NULL,
    from_stage          text        NULL,
    to_stage            text        NULL,
    note                text        NOT NULL DEFAULT '',
    metadata            jsonb       NOT NULL DEFAULT '{}'::jsonb,
    correlation_id      text        NULL,
    created_at          timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT lead_events_kind_length CHECK (char_length(kind) BETWEEN 1 AND 100)
);

CREATE INDEX lead_events_lead_idx ON lead_events (lead_id, created_at);

CREATE TABLE issues (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id              uuid        NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    customer_id         uuid        NULL REFERENCES customers(id) ON DELETE SET NULL,
    conversation_id     uuid        NULL REFERENCES conversations(id) ON DELETE SET NULL,
    title               text        NOT NULL,
    description         text        NOT NULL DEFAULT '',
    -- What broke, in the customer's terms, separated from the internal working
    -- notes that live in issue_events.
    symptom             text        NOT NULL DEFAULT '',
    priority            text        NOT NULL DEFAULT 'medium'
                        CHECK (priority IN ('low','medium','high','urgent')),
    status              text        NOT NULL DEFAULT 'open'
                        CHECK (status IN ('open','triage','in_progress','waiting_customer','resolved','closed')),
    owner_user_id       uuid        NULL REFERENCES users(id) ON DELETE SET NULL,
    -- How many times a human or the assistant pushed it up the queue.
    escalation_count    integer     NOT NULL DEFAULT 0 CHECK (escalation_count >= 0),
    due_at              timestamptz NULL,
    -- An issue waiting on the customer must say what it is waiting for, or the
    -- queue silently stalls.
    waiting_on          text        NULL,
    resolution_notes    text        NULL,
    resolved_at         timestamptz NULL,
    closed_at           timestamptz NULL,
    source_type         text        NOT NULL DEFAULT 'inbound_message'
                        CHECK (source_type IN ('inbound_message','manual','workflow','agent')),
    source_id           uuid        NULL,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT issues_title_length CHECK (char_length(title) BETWEEN 1 AND 200),
    CONSTRAINT issues_resolution_is_terminal CHECK (
        (status IN ('resolved','closed')) = (resolved_at IS NOT NULL)
    )
);

CREATE INDEX issues_queue_idx ON issues (org_id, status, priority, due_at);
CREATE INDEX issues_customer_idx ON issues (org_id, customer_id) WHERE customer_id IS NOT NULL;

CREATE TRIGGER issues_set_updated_at
    BEFORE UPDATE ON issues
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE issue_events (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id              uuid        NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    issue_id            uuid        NOT NULL REFERENCES issues(id) ON DELETE CASCADE,
    kind                text        NOT NULL,
    actor_type          text        NOT NULL CHECK (actor_type IN ('user','agent','workflow','system')),
    actor_id            text        NULL,
    from_status         text        NULL,
    to_status           text        NULL,
    -- Internal discussion lives here, never in a customer-visible message.
    note                text        NOT NULL DEFAULT '',
    metadata            jsonb       NOT NULL DEFAULT '{}'::jsonb,
    correlation_id      text        NULL,
    created_at          timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT issue_events_kind_length CHECK (char_length(kind) BETWEEN 1 AND 100)
);

CREATE INDEX issue_events_issue_idx ON issue_events (issue_id, created_at);

CREATE TABLE tasks (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id              uuid        NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    title               text        NOT NULL,
    description         text        NOT NULL DEFAULT '',
    status              text        NOT NULL DEFAULT 'todo'
                        CHECK (status IN ('todo','in_progress','blocked','done','cancelled')),
    priority            text        NOT NULL DEFAULT 'medium'
                        CHECK (priority IN ('low','medium','high','urgent')),
    owner_user_id       uuid        NULL REFERENCES users(id) ON DELETE SET NULL,
    -- What this task belongs to. At most one of each, all optional; the reason a
    -- task exists is recorded in source_type, not inferred from a link.
    conversation_id     uuid        NULL REFERENCES conversations(id) ON DELETE SET NULL,
    lead_id             uuid        NULL REFERENCES leads(id) ON DELETE SET NULL,
    issue_id            uuid        NULL REFERENCES issues(id) ON DELETE SET NULL,
    workflow_run_id     uuid        NULL REFERENCES workflow_runs(id) ON DELETE SET NULL,
    agent_run_id        uuid        NULL REFERENCES agent_runs(id) ON DELETE SET NULL,
    source_type         text        NOT NULL DEFAULT 'manual'
                        CHECK (source_type IN ('manual','agent','workflow','follow_up','escalation')),
    due_at              timestamptz NULL,
    remind_at           timestamptz NULL,
    completed_at        timestamptz NULL,
    completion_note     text        NULL,
    blocked_reason      text        NULL,
    created_by          uuid        NULL REFERENCES users(id) ON DELETE SET NULL,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT tasks_title_length CHECK (char_length(title) BETWEEN 1 AND 200),
    CONSTRAINT tasks_done_is_terminal CHECK (
        (status = 'done') = (completed_at IS NOT NULL)
    ),
    CONSTRAINT tasks_blocked_needs_reason CHECK (
        status <> 'blocked' OR blocked_reason IS NOT NULL
    ),
    CONSTRAINT tasks_remind_before_due CHECK (
        remind_at IS NULL OR due_at IS NULL OR remind_at <= due_at
    )
);

CREATE INDEX tasks_board_idx ON tasks (org_id, status, priority, due_at);
CREATE INDEX tasks_owner_idx ON tasks (org_id, owner_user_id, status);
CREATE INDEX tasks_reminders_idx ON tasks (remind_at) WHERE remind_at IS NOT NULL AND status NOT IN ('done','cancelled');

CREATE TRIGGER tasks_set_updated_at
    BEFORE UPDATE ON tasks
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE task_events (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id              uuid        NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    task_id             uuid        NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    kind                text        NOT NULL,
    actor_type          text        NOT NULL CHECK (actor_type IN ('user','agent','workflow','system')),
    actor_id            text        NULL,
    from_status         text        NULL,
    to_status           text        NULL,
    note                text        NOT NULL DEFAULT '',
    created_at          timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT task_events_kind_length CHECK (char_length(kind) BETWEEN 1 AND 100)
);

CREATE INDEX task_events_task_idx ON task_events (task_id, created_at);
