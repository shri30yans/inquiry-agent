-- 0006_autonomy_and_approvals.sql
-- Owns: what the assistant is allowed to do without a human, and the record of
-- a human agreeing to a specific thing.
--
-- Autonomy is a policy table, not a prompt. A model cannot talk its way into a
-- permission, and a model-generated confidence number is not authorization -
-- min_confidence below is a floor the policy adds on top of its own decision,
-- never a replacement for it.
--
-- Policy resolution is most-specific-wins, in this order:
--   (channel, action, category)  ->  (channel, action, '*')
--   ->  ('*', action, category)   ->  ('*', action, '*')
--   ->  no match: the action requires approval. Silence means draft.
--
-- An approval is bound to the exact parameters that were shown to the human.
-- params_hash is computed over canonical JSON in code; execution revalidates it
-- so an edited draft cannot be sent under an older approval, and consumed
-- approvals cannot be replayed.

CREATE TABLE autonomy_policies (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id              uuid        NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    channel             text        NOT NULL DEFAULT '*' CHECK (channel IN ('*','email','whatsapp')),
    -- Registry-known action id, e.g. 'email.reply', 'lead.create_or_update'.
    action              text        NOT NULL,
    -- Business category from the agent's classification, e.g. 'faq', 'pricing',
    -- 'custom_quote', 'complaint', 'refund', '*'.
    category            text        NOT NULL DEFAULT '*',
    -- draft              : always produce a proposal, a human sends it
    -- approved_categories: automated only for listed safe categories
    -- bounded_autonomy   : automated within the configured bounds, exceptions
    --                      escalate
    mode                text        NOT NULL DEFAULT 'draft'
                        CHECK (mode IN ('draft','approved_categories','bounded_autonomy')),
    -- Categories mode='approved_categories' will automate. Empty means nothing
    -- is automated even if mode says otherwise, which is the safe failure.
    automated_categories text[]      NOT NULL DEFAULT ARRAY[]::text[],
    -- Floor, not a gate: below it the action escalates regardless of mode.
    min_confidence      numeric(4,3) NOT NULL DEFAULT 0.800 CHECK (min_confidence >= 0 AND min_confidence <= 1),
    -- Refunds and legal commitments are never automatable; the policy layer
    -- refuses them even if an operator sets mode='bounded_autonomy'.
    never_automate      boolean     NOT NULL DEFAULT false,
    max_actions_per_day integer     NOT NULL DEFAULT 50 CHECK (max_actions_per_day >= 0),
    escalate_to_role    text        NULL CHECK (escalate_to_role IN ('owner','admin','agent')),
    enabled             boolean     NOT NULL DEFAULT true,
    -- Bumped on every write so a run can be attributed to the policy that was
    -- in force at decision time.
    revision            integer     NOT NULL DEFAULT 1,
    notes               text        NOT NULL DEFAULT '',
    updated_by          uuid        NULL REFERENCES users(id) ON DELETE SET NULL,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT autonomy_policies_lookup_key UNIQUE (org_id, channel, action, category)
);

CREATE INDEX autonomy_policies_org_idx ON autonomy_policies (org_id, action, enabled);

CREATE TRIGGER autonomy_policies_set_updated_at
    BEFORE UPDATE ON autonomy_policies
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE approvals (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id              uuid        NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    status              text        NOT NULL DEFAULT 'pending'
                        CHECK (status IN ('pending','approved','rejected','expired','revoked','consumed','invalidated')),
    action              text        NOT NULL,
    target_type         text        NOT NULL,
    target_id           uuid        NOT NULL,
    -- The exact parameters the approver saw. Canonicalized then hashed.
    params              jsonb       NOT NULL DEFAULT '{}'::jsonb,
    params_hash         text        NOT NULL CHECK (params_hash ~ '^[a-f0-9]{64}$'),
    -- Bound so a run cannot consume an approval granted against a different
    -- workflow version or conversation.
    workflow_version_id uuid        NULL,
    workflow_run_id     uuid        NULL,
    conversation_id     uuid        NULL REFERENCES conversations(id) ON DELETE CASCADE,
    customer_id         uuid        NULL REFERENCES customers(id) ON DELETE SET NULL,
    requested_by_run_id uuid        NULL,
    request_reason      text        NOT NULL DEFAULT '',
    approver_user_id    uuid        NULL REFERENCES users(id) ON DELETE SET NULL,
    decided_at          timestamptz NULL,
    decision_note       text        NULL,
    expires_at          timestamptz NOT NULL,
    consumed_at         timestamptz NULL,
    -- One consumption, ever. Replay is prevented by this transition plus a
    -- conditional unique index below.
    consumption_token   text        NULL,
    policy_revision     integer     NULL,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT approvals_expiry_after_creation CHECK (expires_at > created_at),
    CONSTRAINT approvals_decision_needs_approver CHECK (
        status NOT IN ('approved','rejected') OR approver_user_id IS NOT NULL
    )
);

CREATE INDEX approvals_pending_idx ON approvals (org_id, created_at) WHERE status = 'pending';
CREATE INDEX approvals_expiry_idx ON approvals (expires_at) WHERE status IN ('pending','approved');
CREATE INDEX approvals_target_idx ON approvals (org_id, target_type, target_id);

-- A consumed approval is history; an approved-but-unconsumed one is a live
-- authorization, and there may be only one per (action, params_hash, target).
CREATE UNIQUE INDEX approvals_single_live_per_target ON approvals (target_type, target_id, params_hash)
    WHERE status IN ('pending','approved');

CREATE TRIGGER approvals_set_updated_at
    BEFORE UPDATE ON approvals
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
