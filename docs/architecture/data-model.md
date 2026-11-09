# Data model

The schema is the result of migrations `0001` through `0033` in `migrations/`. This is a description of the current SQL, not a claim that every table is used by every product flow.

## Tables by domain

| Domain | Tables |
| --- | --- |
| Identity and tenancy | `organizations`, `users`, `user_accounts`, `organization_memberships`, `workspace_invitations`, `audit_events` |
| Channels and provider sync | `channel_accounts`, `channel_credentials`, `provider_events`, `provider_sync_state` |
| Contacts and CRM | `customers`, `customer_identities`, `contact_custom_field_definitions`, `contact_field_values`, `contact_lifecycle_events`, `contact_imports`, `contact_merges`, `leads`, `lead_events` |
| Conversations and inbox | `conversations`, `messages`, `conversation_assignment_events`, `conversation_escalations`, `conversation_notes`, `conversation_note_mentions`, `conversation_activity_events`, `conversation_read_states`, `saved_views`, `notifications`, `message_attachments` |
| Handling and agents | `handling_policies`, `channel_policy_assignments`, `policy_escalation_rules`, `escalation_rules`, `policy_known_answers`, `policy_known_answer_phrases`, `agents`, `agent_versions`, `agent_activations`, `drafts`, `assistant_draft_attempts` |
| Knowledge | `knowledge_items`, `knowledge_events`, `knowledge_unanswered_questions` |
| Workflow rules | `workflows`, `workflow_versions`, `workflow_runs` |
| Delivery and webhooks | `delivery_reconciliation_events`, `outbound_webhook_endpoints`, `outbound_deliveries`, `transactional_email_outbox`, `transactional_email_events`, `transactional_email_suppressions` |
| Website channel | `website_visitors`, `website_sessions`, `website_message_requests` |
| Templates | `email_reply_templates`, `message_templates` |
| Background execution | `background_jobs` |

## Invariants present in SQL

- Tenant-owned rows carry `org_id`; composite unique keys and foreign keys bind related IDs to the same organization and, where applicable, channel account or conversation. Examples include conversation `(id, org_id, account_id)`, message-to-conversation/account, draft-to-conversation/source, visitor/session scope, workflow version/run scope, and membership `(org_id, user_id)`.
- State columns have `CHECK` constraints. Examples include conversation status/resolution timestamp agreement; message direction and delivery state; job lease/status fields; draft review and automatic-send state; attachment staged/stored state; published knowledge approval; workflow and run status; website contact-capture status.
- Triggers maintain `updated_at`, serialize known-answer edits under a policy lock, create agent draft revisions, enforce immutable agent versions/activations and conversation-note immutability, invalidate drafts after activation, require published Agent snapshots on policies, and enforce website contact-capture transitions.
- Idempotency keys and uniqueness constraints cover background jobs, transactional email outbox, provider deliveries, provider messages, website request IDs per visitor, conversation notes per author/request, and one active send intent per draft. The `teammate_replied` activity has a partial unique index on its referenced message ID.
- `inbound_requires_takeover(org, conversation, message)` is a SQL predicate: takeover is required when the conversation flag is set or a later `teammate_replied` activity exists.
- Migration `0030` scopes website message request uniqueness to `(visitor_id, client_request_id)`; `0031` preserves that request ledger after access-session rows expire.

## Schema boundaries

Channel connection data and encrypted credentials are on channel-account records. Response policy assignments are many-to-many through `channel_policy_assignments`; policy behavior and Agent identity/guidance/version data are separate. `messages` records inbound/outbound content and outbound provider status; `drafts` record suggested/reviewed reply state. `delivery_reconciliation_events` records manual resolutions of uncertain message sends. Website visitor credentials are hashes scoped to an origin, channel account and conversation; raw credentials are returned to the visitor only.
