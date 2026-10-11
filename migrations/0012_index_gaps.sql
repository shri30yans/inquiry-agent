-- 0012_index_gaps.sql
-- Owns: indexes required by the access paths this system actually takes.
--
-- PostgreSQL does not create an index for a foreign key. Every FK below that is
-- either (a) a read path ("what does this conversation already have?") or (b) an
-- ON DELETE CASCADE / SET NULL that would otherwise force a sequential scan of
-- the child table, gets an index here.
--
-- Deliberately NOT indexed, with the reason:
--   * write-once attribution columns (created_by, updated_by, approved_by,
--     published_by, invited_by, assigned_by): no query filters on them. Users
--     are disabled (status='disabled') rather than deleted, which is the real
--     product behaviour and removes the cascade scan that would justify them.
--   * org_id columns already leading a composite index.
--   * jsonb blobs (jobs.payload, agent_runs.result, audit_events.metadata,
--     channel_accounts.settings): read by primary key and decoded in Go. A GIN
--     index on data nobody searches is write cost and bloat, not a feature;
--     adding one is a change that must come with a query that needs it.
--   * messages.to_addrs / cc_addrs: "find every conversation with this address"
--     is served by customer_identities, not by scanning recipients.
--
-- Partial indexes are used wherever the nullable column is only ever queried
-- when present: smaller, and they keep the NULL majority out of the index.

-- ---------------------------------------------------------------- threading
-- The reconstruction path for IMAP (no provider thread id) and the reply-chain
-- check before sending. Without these, a reply requires scanning message bodies.
CREATE INDEX messages_in_reply_to_idx ON messages (org_id, in_reply_to)
    WHERE in_reply_to IS NOT NULL;
CREATE INDEX messages_thread_references_idx ON messages USING GIN (thread_references);

-- ---------------------------------------------------------------- inbox
-- "Assigned to me" is the default inbox view.
CREATE INDEX conversations_assignee_idx ON conversations (org_id, assignee_user_id, last_message_at DESC)
    WHERE assignee_user_id IS NOT NULL;

CREATE INDEX conversation_notes_author_idx ON conversation_notes (author_user_id)
    WHERE author_user_id IS NOT NULL;

-- ---------------------------------------------------------------- operations
-- Duplicate suppression and "what already exists for this conversation".
CREATE INDEX leads_conversation_idx ON leads (org_id, conversation_id) WHERE conversation_id IS NOT NULL;
CREATE INDEX leads_customer_open_idx ON leads (org_id, customer_id, stage) WHERE customer_id IS NOT NULL;
CREATE INDEX leads_account_idx ON leads (account_id) WHERE account_id IS NOT NULL;
CREATE INDEX leads_owner_stage_idx ON leads (owner_user_id, stage) WHERE owner_user_id IS NOT NULL;

CREATE INDEX issues_conversation_idx ON issues (org_id, conversation_id) WHERE conversation_id IS NOT NULL;
CREATE INDEX issues_owner_idx ON issues (org_id, owner_user_id, status) WHERE owner_user_id IS NOT NULL;

-- tasks carries five nullable links; each one is both a grouping query and a
-- cascade path from the row it points at.
CREATE INDEX tasks_lead_idx ON tasks (lead_id) WHERE lead_id IS NOT NULL;
CREATE INDEX tasks_issue_idx ON tasks (issue_id) WHERE issue_id IS NOT NULL;
CREATE INDEX tasks_conversation_idx ON tasks (conversation_id) WHERE conversation_id IS NOT NULL;
CREATE INDEX tasks_workflow_run_idx ON tasks (workflow_run_id) WHERE workflow_run_id IS NOT NULL;
CREATE INDEX tasks_agent_run_idx ON tasks (agent_run_id) WHERE agent_run_id IS NOT NULL;
CREATE INDEX tasks_owner_open_idx ON tasks (org_id, owner_user_id, status) WHERE owner_user_id IS NOT NULL;

-- ---------------------------------------------------------------- workflows
CREATE INDEX workflow_runs_workflow_idx ON workflow_runs (org_id, workflow_id, started_at DESC);
CREATE INDEX workflow_runs_version_idx ON workflow_runs (workflow_version_id);
CREATE INDEX workflow_runs_customer_idx ON workflow_runs (customer_id) WHERE customer_id IS NOT NULL;
CREATE INDEX workflow_step_runs_approval_idx ON workflow_step_runs (approval_id) WHERE approval_id IS NOT NULL;
CREATE INDEX workflow_run_jobs_job_idx ON workflow_run_jobs (job_id);

-- Trigger matching: which active workflow handles this kind of inbound event.
CREATE INDEX workflows_trigger_match_idx ON workflows (org_id, trigger_kind) WHERE status = 'active';

-- ---------------------------------------------------------------- agents
-- "Show me this assistant's runs" and the run->trace direction already covered
-- by agent_run_steps_run_idx; this is the reverse FK scan.
CREATE INDEX agent_runs_version_idx ON agent_runs (agent_version_id);

-- ---------------------------------------------------------------- approvals
CREATE INDEX approvals_conversation_idx ON approvals (conversation_id) WHERE conversation_id IS NOT NULL;
CREATE INDEX approvals_run_idx ON approvals (workflow_run_id) WHERE workflow_run_id IS NOT NULL;
CREATE INDEX approvals_agent_run_idx ON approvals (requested_by_run_id) WHERE requested_by_run_id IS NOT NULL;
CREATE INDEX approvals_approver_idx ON approvals (approver_user_id) WHERE approver_user_id IS NOT NULL;
CREATE INDEX approvals_version_idx ON approvals (workflow_version_id) WHERE workflow_version_id IS NOT NULL;

-- ---------------------------------------------------------------- drafts
CREATE INDEX drafts_agent_run_idx ON drafts (agent_run_id) WHERE agent_run_id IS NOT NULL;
CREATE INDEX drafts_step_run_idx ON drafts (workflow_step_run_id) WHERE workflow_step_run_id IS NOT NULL;
CREATE INDEX drafts_sent_message_idx ON drafts (sent_message_id) WHERE sent_message_id IS NOT NULL;
CREATE INDEX drafts_reviewer_idx ON drafts (reviewed_by) WHERE reviewed_by IS NOT NULL;

CREATE INDEX messages_agent_run_idx ON messages (agent_run_id) WHERE agent_run_id IS NOT NULL;
CREATE INDEX messages_step_run_idx ON messages (workflow_step_run_id) WHERE workflow_step_run_id IS NOT NULL;

-- ---------------------------------------------------------------- knowledge
CREATE INDEX knowledge_items_supersedes_idx ON knowledge_items (supersedes_id) WHERE supersedes_id IS NOT NULL;
CREATE INDEX knowledge_items_source_current_idx ON knowledge_items (source_id, version DESC);
CREATE INDEX knowledge_sources_file_idx ON knowledge_sources (file_asset_id) WHERE file_asset_id IS NOT NULL;

-- ---------------------------------------------------------------- documents
CREATE INDEX document_versions_file_asset_idx ON document_versions (file_asset_id);
CREATE INDEX document_versions_source_file_idx ON document_versions (source_file_asset_id)
    WHERE source_file_asset_id IS NOT NULL;
CREATE INDEX document_versions_supersedes_idx ON document_versions (supersedes_version_id)
    WHERE supersedes_version_id IS NOT NULL;
CREATE INDEX document_versions_approval_idx ON document_versions (approval_id) WHERE approval_id IS NOT NULL;
CREATE INDEX document_versions_sent_message_idx ON document_versions (sent_message_id)
    WHERE sent_message_id IS NOT NULL;
CREATE INDEX documents_lead_idx ON documents (lead_id) WHERE lead_id IS NOT NULL;
CREATE INDEX documents_customer_idx ON documents (customer_id) WHERE customer_id IS NOT NULL;
CREATE INDEX documents_conversation_idx ON documents (conversation_id) WHERE conversation_id IS NOT NULL;

-- ---------------------------------------------------------------- channels
CREATE INDEX provider_events_account_idx ON provider_events (account_id) WHERE account_id IS NOT NULL;

-- ---------------------------------------------------------------- customers
-- Merge traversal: "where did this row go".
CREATE INDEX customers_merged_into_idx ON customers (merged_into) WHERE merged_into IS NOT NULL;

-- ---------------------------------------------------------------- assignments
CREATE INDEX conversation_assignments_assignee_idx ON conversation_assignments (assigned_to, created_at DESC)
    WHERE assigned_to IS NOT NULL;
