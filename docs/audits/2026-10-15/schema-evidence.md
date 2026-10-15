# Schema evidence — 15 October 2026

Catalog captured from the isolated PostgreSQL 17 scratch database `inquiry_audit_20261015_test` after the repository integration suite applied the current three baseline migrations. This is schema evidence, not an inventory of production rows or deployed Supabase privileges. No production data was queried.

37 public tables including `schema_migrations`; 36 application tables; 144 indexes (including constraint indexes); 93 foreign keys; 24 application triggers; four application functions; no native enum types; zero RLS-enabled public tables. Status vocabularies are text CHECK constraints, listed below.

Extension-owned functions/operators/types are supplied by `citext` and `pgcrypto`; `plpgsql` is also installed. They are not application routines. Each application column, JSONB field, CHECK, unique constraint, FK, index, trigger and function appears below. Non-test consumers are lexical source references, not proof that every listed branch executes.

## assistant_channel_policies

RLS enabled: **false**.

Actual non-test source references: [internal/assistant/repository.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/assistant/repository.go), [internal/inbox/automatic_replies.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/automatic_replies.go), [internal/httpapi/assistant.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/assistant.go), [services/api/main.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/services/api/main.go)

| Column | Type | Nullable | Default |
|---|---|---|---|
| `org_id` | `uuid / uuid` | NO | `—` |
| `channel` | `text / text` | NO | `—` |
| `instructions` | `text / text` | NO | `''::text` |
| `reply_mode` | `text / text` | NO | `'off'::text` |
| `handoff_message` | `text / text` | NO | `'I’m checking with our team and will get back to you.'::text` |
| `updated_by` | `uuid / uuid` | YES | `—` |
| `created_at` | `timestamp with time zone / timestamptz` | NO | `now()` |
| `updated_at` | `timestamp with time zone / timestamptz` | NO | `now()` |

Constraints:

```sql
CHECK ((channel = ANY (ARRAY['email'::text, 'whatsapp'::text])));
CHECK (((length(btrim(handoff_message)) >= 1) AND (length(btrim(handoff_message)) <= 500)));
CHECK ((char_length(instructions) <= 4000));
CHECK ((reply_mode = ANY (ARRAY['off'::text, 'draft_only'::text, 'safe_auto'::text])));
FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
FOREIGN KEY (updated_by) REFERENCES users(id) ON DELETE SET NULL;
PRIMARY KEY (org_id, channel);
```

Indexes:

```sql
CREATE UNIQUE INDEX assistant_channel_policies_pkey ON public.assistant_channel_policies USING btree (org_id, channel);
```

Triggers:

```sql
CREATE TRIGGER assistant_channel_policies_set_updated_at BEFORE UPDATE ON public.assistant_channel_policies FOR EACH ROW EXECUTE FUNCTION set_updated_at();
```

## assistant_draft_attempts

RLS enabled: **false**.

Actual non-test source references: [internal/assistant/repository.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/assistant/repository.go), [internal/httpapi/health.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/health.go)

| Column | Type | Nullable | Default |
|---|---|---|---|
| `source_message_id` | `uuid / uuid` | NO | `—` |
| `org_id` | `uuid / uuid` | NO | `—` |
| `attempts` | `integer / int4` | NO | `—` |
| `last_error` | `text / text` | NO | `—` |
| `next_attempt_at` | `timestamp with time zone / timestamptz` | NO | `—` |
| `updated_at` | `timestamp with time zone / timestamptz` | NO | `now()` |

Constraints:

```sql
CHECK ((attempts > 0));
CHECK ((char_length(last_error) <= 500));
FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
FOREIGN KEY (source_message_id) REFERENCES messages(id) ON DELETE CASCADE;
PRIMARY KEY (source_message_id);
```

Indexes:

```sql
CREATE INDEX assistant_draft_attempts_org_idx ON public.assistant_draft_attempts USING btree (org_id);
CREATE UNIQUE INDEX assistant_draft_attempts_pkey ON public.assistant_draft_attempts USING btree (source_message_id);
```

## audit_events

RLS enabled: **false**.

Actual non-test source references: [internal/identity/domain.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/identity/domain.go), [internal/identity/repository.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/identity/repository.go), [internal/platform/ids/ids.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/platform/ids/ids.go)

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `uuid / uuid` | NO | `gen_random_uuid()` |
| `org_id` | `uuid / uuid` | NO | `—` |
| `actor_type` | `text / text` | NO | `—` |
| `actor_id` | `text / text` | YES | `—` |
| `action` | `text / text` | NO | `—` |
| `target_type` | `text / text` | NO | `—` |
| `target_id` | `uuid / uuid` | NO | `—` |
| `outcome` | `text / text` | NO | `'succeeded'::text` |
| `reason` | `text / text` | YES | `—` |
| `correlation_id` | `text / text` | YES | `—` |
| `request_id` | `text / text` | YES | `—` |
| `metadata` | `jsonb / jsonb` | NO | `'{}'::jsonb` |
| `created_at` | `timestamp with time zone / timestamptz` | NO | `now()` |

Constraints:

```sql
CHECK ((char_length(action) <= 200));
CHECK ((actor_type = ANY (ARRAY['user'::text, 'worker'::text, 'agent'::text, 'system'::text, 'provider'::text, 'approval'::text])));
CHECK ((btrim(action) <> ''::text));
CHECK ((outcome = ANY (ARRAY['succeeded'::text, 'failed'::text, 'denied'::text, 'unknown'::text])));
FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
PRIMARY KEY (id);
```

Indexes:

```sql
CREATE INDEX audit_events_correlation_idx ON public.audit_events USING btree (correlation_id) WHERE (correlation_id IS NOT NULL);
CREATE INDEX audit_events_org_time_idx ON public.audit_events USING btree (org_id, created_at DESC);
CREATE UNIQUE INDEX audit_events_pkey ON public.audit_events USING btree (id);
CREATE INDEX audit_events_target_idx ON public.audit_events USING btree (org_id, target_type, target_id, created_at DESC);
```

Triggers:

```sql
CREATE TRIGGER audit_events_reject_mutation BEFORE DELETE OR UPDATE ON public.audit_events FOR EACH ROW EXECUTE FUNCTION audit_events_is_append_only();
```

## background_jobs

RLS enabled: **false**.

Actual non-test source references: [internal/jobs/queue.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/jobs/queue.go)

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `uuid / uuid` | NO | `gen_random_uuid()` |
| `job_type` | `text / text` | NO | `—` |
| `payload` | `jsonb / jsonb` | NO | `'{}'::jsonb` |
| `payload_hash` | `bytea / bytea` | NO | `—` |
| `idempotency_key` | `text / text` | NO | `—` |
| `status` | `text / text` | NO | `'queued'::text` |
| `attempts` | `integer / int4` | NO | `0` |
| `max_attempts` | `integer / int4` | NO | `8` |
| `available_at` | `timestamp with time zone / timestamptz` | NO | `now()` |
| `locked_by` | `text / text` | YES | `—` |
| `lease_token` | `uuid / uuid` | YES | `—` |
| `lease_until` | `timestamp with time zone / timestamptz` | YES | `—` |
| `last_error` | `text / text` | YES | `—` |
| `created_at` | `timestamp with time zone / timestamptz` | NO | `now()` |
| `updated_at` | `timestamp with time zone / timestamptz` | NO | `now()` |
| `completed_at` | `timestamp with time zone / timestamptz` | YES | `—` |

Constraints:

```sql
CHECK ((attempts >= 0));
CHECK ((((status = 'running'::text) AND (locked_by IS NOT NULL) AND (lease_token IS NOT NULL) AND (lease_until IS NOT NULL)) OR ((status <> 'running'::text) AND (locked_by IS NULL) AND (lease_token IS NULL) AND (lease_until IS NULL))));
CHECK (((status = 'completed'::text) = (completed_at IS NOT NULL)));
CHECK (((length(idempotency_key) >= 1) AND (length(idempotency_key) <= 240)));
CHECK (((length(job_type) >= 1) AND (length(job_type) <= 120)));
CHECK (((max_attempts >= 1) AND (max_attempts <= 20)));
CHECK ((jsonb_typeof(payload) = 'object'::text));
CHECK ((octet_length(payload_hash) = 32));
CHECK ((status = ANY (ARRAY['queued'::text, 'retry'::text, 'running'::text, 'completed'::text, 'dead'::text])));
PRIMARY KEY (id);
UNIQUE (idempotency_key);
```

Indexes:

```sql
CREATE INDEX background_jobs_completed_idx ON public.background_jobs USING btree (completed_at) WHERE (status = 'completed'::text);
CREATE INDEX background_jobs_dead_idx ON public.background_jobs USING btree (updated_at DESC) WHERE (status = 'dead'::text);
CREATE INDEX background_jobs_due_idx ON public.background_jobs USING btree (available_at, created_at) WHERE (status = ANY (ARRAY['queued'::text, 'retry'::text]));
CREATE INDEX background_jobs_expired_lease_idx ON public.background_jobs USING btree (lease_until) WHERE (status = 'running'::text);
CREATE UNIQUE INDEX background_jobs_idempotency_key_key ON public.background_jobs USING btree (idempotency_key);
CREATE UNIQUE INDEX background_jobs_pkey ON public.background_jobs USING btree (id);
```

## channel_accounts

RLS enabled: **false**.

Actual non-test source references: [internal/assistant/repository.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/assistant/repository.go), [internal/inbox/whatsapp.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/whatsapp.go), [internal/inbox/replies.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/replies.go), [internal/inbox/email.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/email.go), [internal/inbox/automatic_replies.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/automatic_replies.go), [internal/workflows/management_repository.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/workflows/management_repository.go), [internal/httpapi/replies.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/replies.go), [internal/httpapi/workflow_generation.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/workflow_generation.go), [internal/httpapi/health.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/health.go), [internal/httpapi/templates.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/templates.go), [internal/integrations/messaging/messaging.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/integrations/messaging/messaging.go), [internal/integrations/messaging/whatsappcloud/webhook.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/integrations/messaging/whatsappcloud/webhook.go), [internal/integrations/messaging/whatsappcloud/whatsappcloud.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/integrations/messaging/whatsappcloud/whatsappcloud.go), [internal/integrations/messaging/whatsappcloud/settings.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/integrations/messaging/whatsappcloud/settings.go), [internal/integrations/email/email.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/integrations/email/email.go), [internal/integrations/email/imapsmtp/auth.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/integrations/email/imapsmtp/auth.go), [internal/integrations/email/imapsmtp/settings.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/integrations/email/imapsmtp/settings.go), [internal/integrations/email/imapsmtp/imapsmtp.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/integrations/email/imapsmtp/imapsmtp.go), [internal/channels/repository.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/channels/repository.go), [services/api/main.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/services/api/main.go), [workers/worker/main.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/workers/worker/main.go)

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `uuid / uuid` | NO | `gen_random_uuid()` |
| `org_id` | `uuid / uuid` | NO | `—` |
| `channel` | `text / text` | NO | `—` |
| `provider` | `text / text` | NO | `—` |
| `status` | `text / text` | NO | `'needs_attention'::text` |
| `display_name` | `text / text` | NO | `''::text` |
| `from_address` | `USER-DEFINED / citext` | NO | `—` |
| `reply_to` | `USER-DEFINED / citext` | YES | `—` |
| `bcc_address` | `USER-DEFINED / citext` | YES | `—` |
| `signature_text` | `text / text` | NO | `''::text` |
| `capabilities` | `jsonb / jsonb` | NO | `'{}'::jsonb` |
| `settings` | `jsonb / jsonb` | NO | `'{}'::jsonb` |
| `last_error` | `text / text` | YES | `—` |
| `last_error_at` | `timestamp with time zone / timestamptz` | YES | `—` |
| `created_at` | `timestamp with time zone / timestamptz` | NO | `now()` |
| `updated_at` | `timestamp with time zone / timestamptz` | NO | `now()` |
| `inbox_status` | `text / text` | NO | `'not_connected'::text` |
| `outbox_status` | `text / text` | NO | `'not_connected'::text` |

Constraints:

```sql
CHECK (((status <> 'active'::text) OR (settings <> '{}'::jsonb)));
CHECK ((channel = ANY (ARRAY['email'::text, 'whatsapp'::text])));
CHECK ((((channel = 'email'::text) AND ((status <> 'active'::text) OR (inbox_status = 'connected'::text))) OR ((channel <> 'email'::text) AND (inbox_status = 'not_connected'::text) AND (outbox_status = 'not_connected'::text))));
CHECK ((inbox_status = ANY (ARRAY['not_connected'::text, 'connected'::text, 'needs_attention'::text])));
CHECK ((outbox_status = ANY (ARRAY['not_connected'::text, 'connected'::text, 'needs_attention'::text])));
CHECK ((((channel = 'email'::text) AND (provider = 'imap_smtp'::text)) OR ((channel = 'whatsapp'::text) AND (provider = 'whatsapp_cloud'::text))));
CHECK ((status = ANY (ARRAY['unverified'::text, 'needs_attention'::text, 'active'::text, 'disabled'::text])));
FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
PRIMARY KEY (id);
UNIQUE (id, org_id);
UNIQUE (org_id, channel, from_address);
```

Indexes:

```sql
CREATE UNIQUE INDEX channel_accounts_id_org_key ON public.channel_accounts USING btree (id, org_id);
CREATE UNIQUE INDEX channel_accounts_org_address_key ON public.channel_accounts USING btree (org_id, channel, from_address);
CREATE INDEX channel_accounts_org_idx ON public.channel_accounts USING btree (org_id, status);
CREATE UNIQUE INDEX channel_accounts_pkey ON public.channel_accounts USING btree (id);
CREATE UNIQUE INDEX channel_accounts_whatsapp_phone_number_id_key ON public.channel_accounts USING btree (((settings ->> 'phone_number_id'::text))) WHERE ((channel = 'whatsapp'::text) AND (provider = 'whatsapp_cloud'::text) AND (settings ? 'phone_number_id'::text));
```

Triggers:

```sql
CREATE TRIGGER channel_accounts_set_updated_at BEFORE UPDATE ON public.channel_accounts FOR EACH ROW EXECUTE FUNCTION set_updated_at();
```

## channel_credentials

RLS enabled: **false**.

Actual non-test source references: [internal/inbox/email.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/email.go), [internal/inbox/automatic_replies.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/automatic_replies.go), [internal/integrations/messaging/messaging.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/integrations/messaging/messaging.go), [internal/integrations/messaging/whatsappcloud/whatsappcloud.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/integrations/messaging/whatsappcloud/whatsappcloud.go), [internal/integrations/email/imapsmtp/imapsmtp.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/integrations/email/imapsmtp/imapsmtp.go), [internal/channels/repository.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/channels/repository.go)

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `uuid / uuid` | NO | `gen_random_uuid()` |
| `account_id` | `uuid / uuid` | NO | `—` |
| `credential_key` | `text / text` | NO | `—` |
| `secret_ciphertext` | `text / text` | NO | `''::text` |
| `refresh_ciphertext` | `text / text` | NO | `''::text` |
| `expires_at` | `timestamp with time zone / timestamptz` | YES | `—` |
| `scopes` | `text / text` | YES | `—` |
| `created_at` | `timestamp with time zone / timestamptz` | NO | `now()` |
| `updated_at` | `timestamp with time zone / timestamptz` | NO | `now()` |

Constraints:

```sql
CHECK (((secret_ciphertext <> ''::text) OR (refresh_ciphertext <> ''::text)));
FOREIGN KEY (account_id) REFERENCES channel_accounts(id) ON DELETE CASCADE;
PRIMARY KEY (id);
UNIQUE (account_id, credential_key);
```

Indexes:

```sql
CREATE UNIQUE INDEX channel_credentials_account_credential_key_key ON public.channel_credentials USING btree (account_id, credential_key);
CREATE INDEX channel_credentials_expiry_idx ON public.channel_credentials USING btree (expires_at) WHERE (expires_at IS NOT NULL);
CREATE UNIQUE INDEX channel_credentials_pkey ON public.channel_credentials USING btree (id);
```

Triggers:

```sql
CREATE TRIGGER channel_credentials_set_updated_at BEFORE UPDATE ON public.channel_credentials FOR EACH ROW EXECUTE FUNCTION set_updated_at();
```

## conversation_assignment_events

RLS enabled: **false**.

Actual non-test source references: [internal/inbox/escalation.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/escalation.go), [internal/workflows/runtime.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/workflows/runtime.go), [internal/httpapi/conversations.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/conversations.go), [internal/httpapi/manual_escalation.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/manual_escalation.go)

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `uuid / uuid` | NO | `gen_random_uuid()` |
| `org_id` | `uuid / uuid` | NO | `—` |
| `conversation_id` | `uuid / uuid` | NO | `—` |
| `previous_user_id` | `uuid / uuid` | YES | `—` |
| `assigned_user_id` | `uuid / uuid` | YES | `—` |
| `actor_user_id` | `uuid / uuid` | YES | `—` |
| `source` | `text / text` | NO | `—` |
| `created_at` | `timestamp with time zone / timestamptz` | NO | `now()` |

Constraints:

```sql
CHECK ((source = ANY (ARRAY['manual'::text, 'escalation'::text, 'automation'::text])));
FOREIGN KEY (actor_user_id) REFERENCES users(id) ON DELETE SET NULL;
FOREIGN KEY (assigned_user_id) REFERENCES users(id) ON DELETE SET NULL;
FOREIGN KEY (conversation_id) REFERENCES conversations(id) ON DELETE CASCADE;
FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
FOREIGN KEY (previous_user_id) REFERENCES users(id) ON DELETE SET NULL;
PRIMARY KEY (id);
```

Indexes:

```sql
CREATE INDEX conversation_assignment_events_conversation_idx ON public.conversation_assignment_events USING btree (org_id, conversation_id, created_at DESC);
CREATE UNIQUE INDEX conversation_assignment_events_pkey ON public.conversation_assignment_events USING btree (id);
```

## conversation_escalations

RLS enabled: **false**.

Actual non-test source references: [internal/inbox/escalation.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/escalation.go), [internal/inbox/notifications.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/notifications.go), [internal/inbox/automatic_replies.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/automatic_replies.go), [internal/workflows/runtime.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/workflows/runtime.go), [internal/httpapi/escalations_queue.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/escalations_queue.go), [internal/httpapi/conversations.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/conversations.go), [internal/httpapi/manual_escalation.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/manual_escalation.go), [internal/analytics/repository.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/analytics/repository.go)

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `uuid / uuid` | NO | `gen_random_uuid()` |
| `org_id` | `uuid / uuid` | NO | `—` |
| `conversation_id` | `uuid / uuid` | NO | `—` |
| `source_message_id` | `uuid / uuid` | NO | `—` |
| `rule_id` | `uuid / uuid` | YES | `—` |
| `reason` | `text / text` | NO | `—` |
| `created_at` | `timestamp with time zone / timestamptz` | NO | `now()` |
| `sla_due_at` | `timestamp with time zone / timestamptz` | YES | `—` |
| `sla_notified_at` | `timestamp with time zone / timestamptz` | YES | `—` |
| `workflow_run_id` | `uuid / uuid` | YES | `—` |

Constraints:

```sql
FOREIGN KEY (conversation_id) REFERENCES conversations(id) ON DELETE CASCADE;
FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
FOREIGN KEY (rule_id) REFERENCES escalation_rules(id) ON DELETE SET NULL;
FOREIGN KEY (source_message_id) REFERENCES messages(id) ON DELETE CASCADE;
FOREIGN KEY (workflow_run_id) REFERENCES workflow_runs(id) ON DELETE SET NULL;
PRIMARY KEY (id);
```

Indexes:

```sql
CREATE INDEX conversation_escalations_conversation_idx ON public.conversation_escalations USING btree (org_id, conversation_id, created_at DESC);
CREATE UNIQUE INDEX conversation_escalations_pkey ON public.conversation_escalations USING btree (id);
CREATE UNIQUE INDEX conversation_escalations_rule_source_key ON public.conversation_escalations USING btree (source_message_id) WHERE (rule_id IS NOT NULL);
CREATE INDEX conversation_escalations_sla_due_idx ON public.conversation_escalations USING btree (sla_due_at) WHERE ((sla_due_at IS NOT NULL) AND (sla_notified_at IS NULL));
```

## conversations

RLS enabled: **false**.

Actual non-test source references: [internal/assistant/repository.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/assistant/repository.go), [internal/inbox/whatsapp.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/whatsapp.go), [internal/inbox/replies.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/replies.go), [internal/inbox/escalation.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/escalation.go), [internal/inbox/notifications.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/notifications.go), [internal/inbox/email.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/email.go), [internal/inbox/automatic_replies.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/automatic_replies.go), [internal/inbox/customers.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/customers.go), [internal/identity/authorization.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/identity/authorization.go), [internal/leads/postgres_repository.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/leads/postgres_repository.go), [internal/contacts/service.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/contacts/service.go), [internal/contacts/postgres_repository.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/contacts/postgres_repository.go), [internal/workflows/management_repository.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/workflows/management_repository.go), [internal/workflows/runtime.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/workflows/runtime.go), [internal/workflows/retry.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/workflows/retry.go), [internal/httpapi/reconciliation.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/reconciliation.go), [internal/httpapi/health.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/health.go), [internal/httpapi/escalations_queue.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/escalations_queue.go), [internal/httpapi/attachments.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/attachments.go), [internal/httpapi/routes.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/routes.go), [internal/httpapi/conversations.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/conversations.go), [internal/httpapi/manual_escalation.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/manual_escalation.go), [internal/integrations/messaging/messaging.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/integrations/messaging/messaging.go), [internal/transactionalemail/email.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/transactionalemail/email.go), [internal/analytics/repository.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/analytics/repository.go), [services/api/main.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/services/api/main.go)

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `uuid / uuid` | NO | `gen_random_uuid()` |
| `org_id` | `uuid / uuid` | NO | `—` |
| `account_id` | `uuid / uuid` | NO | `—` |
| `channel` | `text / text` | NO | `—` |
| `provider_thread_id` | `text / text` | YES | `—` |
| `subject` | `text / text` | NO | `''::text` |
| `customer_id` | `uuid / uuid` | YES | `—` |
| `status` | `text / text` | NO | `'open'::text` |
| `assignee_user_id` | `uuid / uuid` | YES | `—` |
| `human_takeover` | `boolean / bool` | NO | `false` |
| `unread_count` | `integer / int4` | NO | `0` |
| `message_count` | `integer / int4` | NO | `0` |
| `last_message_at` | `timestamp with time zone / timestamptz` | YES | `—` |
| `first_inbound_at` | `timestamp with time zone / timestamptz` | YES | `—` |
| `resolved_at` | `timestamp with time zone / timestamptz` | YES | `—` |
| `label` | `text / text` | YES | `—` |
| `snoozed_until` | `timestamp with time zone / timestamptz` | YES | `—` |
| `created_at` | `timestamp with time zone / timestamptz` | NO | `now()` |
| `updated_at` | `timestamp with time zone / timestamptz` | NO | `now()` |

Constraints:

```sql
CHECK ((channel = ANY (ARRAY['email'::text, 'whatsapp'::text])));
CHECK ((message_count >= 0));
CHECK (((status = 'resolved'::text) = (resolved_at IS NOT NULL)));
CHECK ((status = ANY (ARRAY['open'::text, 'waiting_customer'::text, 'pending_approval'::text, 'needs_attention'::text, 'resolved'::text, 'archived'::text])));
CHECK ((unread_count >= 0));
FOREIGN KEY (account_id, org_id) REFERENCES channel_accounts(id, org_id) ON DELETE CASCADE;
FOREIGN KEY (org_id, assignee_user_id) REFERENCES organization_memberships(org_id, user_id) ON DELETE SET NULL (assignee_user_id);
FOREIGN KEY (customer_id, org_id) REFERENCES customers(id, org_id) ON DELETE SET NULL (customer_id);
FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
PRIMARY KEY (id);
UNIQUE (id, org_id, account_id);
UNIQUE (id, org_id);
UNIQUE (account_id, provider_thread_id);
```

Indexes:

```sql
CREATE INDEX conversations_account_org_idx ON public.conversations USING btree (account_id, org_id);
CREATE INDEX conversations_assignee_idx ON public.conversations USING btree (org_id, assignee_user_id, last_message_at DESC) WHERE (assignee_user_id IS NOT NULL);
CREATE INDEX conversations_customer_idx ON public.conversations USING btree (org_id, customer_id) WHERE (customer_id IS NOT NULL);
CREATE UNIQUE INDEX conversations_id_org_account_key ON public.conversations USING btree (id, org_id, account_id);
CREATE UNIQUE INDEX conversations_id_org_key ON public.conversations USING btree (id, org_id);
CREATE UNIQUE INDEX conversations_pkey ON public.conversations USING btree (id);
CREATE UNIQUE INDEX conversations_provider_thread_key ON public.conversations USING btree (account_id, provider_thread_id);
CREATE INDEX conversations_queue_idx ON public.conversations USING btree (org_id, status, last_message_at DESC);
CREATE INDEX conversations_snooze_idx ON public.conversations USING btree (snoozed_until) WHERE (snoozed_until IS NOT NULL);
```

Triggers:

```sql
CREATE TRIGGER conversations_set_updated_at BEFORE UPDATE ON public.conversations FOR EACH ROW EXECUTE FUNCTION set_updated_at();
```

## customer_identities

RLS enabled: **false**.

Actual non-test source references: [internal/inbox/customers.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/customers.go), [internal/contacts/postgres_repository.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/contacts/postgres_repository.go), [internal/httpapi/conversations.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/conversations.go), [internal/integrations/messaging/messaging.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/integrations/messaging/messaging.go)

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `uuid / uuid` | NO | `gen_random_uuid()` |
| `org_id` | `uuid / uuid` | NO | `—` |
| `customer_id` | `uuid / uuid` | NO | `—` |
| `kind` | `text / text` | NO | `—` |
| `value` | `text / text` | NO | `—` |
| `raw_value` | `text / text` | NO | `—` |
| `channel` | `text / text` | YES | `—` |
| `verified_by` | `text / text` | NO | `'system'::text` |
| `verified_at` | `timestamp with time zone / timestamptz` | YES | `—` |
| `confidence` | `numeric / numeric` | NO | `1.000` |
| `first_seen_at` | `timestamp with time zone / timestamptz` | NO | `now()` |
| `last_seen_at` | `timestamp with time zone / timestamptz` | NO | `now()` |
| `created_at` | `timestamp with time zone / timestamptz` | NO | `now()` |
| `updated_at` | `timestamp with time zone / timestamptz` | NO | `now()` |

Constraints:

```sql
CHECK ((channel = ANY (ARRAY['email'::text, 'whatsapp'::text, 'manual'::text, 'import'::text])));
CHECK (((confidence >= (0)::numeric) AND (confidence <= (1)::numeric)));
CHECK ((kind = ANY (ARRAY['email'::text, 'phone'::text, 'provider_id'::text, 'handle'::text])));
CHECK ((btrim(value) <> ''::text));
CHECK ((verified_by = ANY (ARRAY['system'::text, 'user'::text, 'provider'::text])));
CHECK (((verified_by = 'system'::text) OR (verified_at IS NOT NULL)));
FOREIGN KEY (customer_id, org_id) REFERENCES customers(id, org_id) ON DELETE CASCADE;
FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
PRIMARY KEY (id);
UNIQUE (org_id, kind, value);
```

Indexes:

```sql
CREATE INDEX customer_identities_customer_idx ON public.customer_identities USING btree (customer_id);
CREATE UNIQUE INDEX customer_identities_org_kind_value_key ON public.customer_identities USING btree (org_id, kind, value);
CREATE UNIQUE INDEX customer_identities_pkey ON public.customer_identities USING btree (id);
```

Triggers:

```sql
CREATE TRIGGER customer_identities_set_updated_at BEFORE UPDATE ON public.customer_identities FOR EACH ROW EXECUTE FUNCTION set_updated_at();
```

## customers

RLS enabled: **false**.

Actual non-test source references: [internal/inbox/customers.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/customers.go), [internal/contacts/postgres_repository.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/contacts/postgres_repository.go), [internal/httpapi/conversations.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/conversations.go), [internal/integrations/messaging/messaging.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/integrations/messaging/messaging.go)

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `uuid / uuid` | NO | `gen_random_uuid()` |
| `org_id` | `uuid / uuid` | NO | `—` |
| `display_name` | `text / text` | NO | `''::text` |
| `company` | `text / text` | NO | `''::text` |
| `notes` | `text / text` | NO | `''::text` |
| `source_channel` | `text / text` | YES | `—` |
| `status` | `text / text` | NO | `'active'::text` |
| `merged_into` | `uuid / uuid` | YES | `—` |
| `merged_at` | `timestamp with time zone / timestamptz` | YES | `—` |
| `merge_reason` | `text / text` | YES | `—` |
| `created_at` | `timestamp with time zone / timestamptz` | NO | `now()` |
| `updated_at` | `timestamp with time zone / timestamptz` | NO | `now()` |
| `tags` | `ARRAY / _text` | NO | `ARRAY[]::text[]` |
| `custom_fields` | `jsonb / jsonb` | NO | `'{}'::jsonb` |

Constraints:

```sql
CHECK ((jsonb_typeof(custom_fields) = 'object'::text));
CHECK (((merged_into IS NULL) = (merged_at IS NULL)));
CHECK (((merged_into IS NULL) OR (merged_into <> id)));
CHECK ((source_channel = ANY (ARRAY['email'::text, 'whatsapp'::text, 'manual'::text, 'import'::text, 'workflow'::text])));
CHECK ((status = ANY (ARRAY['active'::text, 'archived'::text])));
FOREIGN KEY (merged_into, org_id) REFERENCES customers(id, org_id) ON DELETE SET NULL (merged_into);
FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
PRIMARY KEY (id);
UNIQUE (id, org_id);
```

Indexes:

```sql
CREATE UNIQUE INDEX customers_id_org_key ON public.customers USING btree (id, org_id);
CREATE INDEX customers_merged_into_idx ON public.customers USING btree (merged_into) WHERE (merged_into IS NOT NULL);
CREATE INDEX customers_merged_into_org_idx ON public.customers USING btree (merged_into, org_id) WHERE (merged_into IS NOT NULL);
CREATE INDEX customers_org_name_idx ON public.customers USING btree (org_id, lower(display_name) text_pattern_ops);
CREATE INDEX customers_org_status_idx ON public.customers USING btree (org_id, status, updated_at DESC);
CREATE INDEX customers_org_tags_idx ON public.customers USING gin (tags);
CREATE UNIQUE INDEX customers_pkey ON public.customers USING btree (id);
```

Triggers:

```sql
CREATE TRIGGER customers_set_updated_at BEFORE UPDATE ON public.customers FOR EACH ROW EXECUTE FUNCTION set_updated_at();
```

## delivery_reconciliation_events

RLS enabled: **false**.

Actual non-test source references: [internal/httpapi/reconciliation.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/reconciliation.go)

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `uuid / uuid` | NO | `gen_random_uuid()` |
| `org_id` | `uuid / uuid` | NO | `—` |
| `message_id` | `uuid / uuid` | NO | `—` |
| `actor_user_id` | `uuid / uuid` | YES | `—` |
| `previous_status` | `text / text` | NO | `—` |
| `resolved_status` | `text / text` | NO | `—` |
| `reason` | `text / text` | NO | `—` |
| `created_at` | `timestamp with time zone / timestamptz` | NO | `now()` |

Constraints:

```sql
CHECK ((previous_status = 'unknown'::text));
CHECK (((char_length(TRIM(BOTH FROM reason)) >= 1) AND (char_length(TRIM(BOTH FROM reason)) <= 1000)));
CHECK ((resolved_status = ANY (ARRAY['delivered'::text, 'failed'::text])));
FOREIGN KEY (actor_user_id) REFERENCES users(id) ON DELETE SET NULL;
FOREIGN KEY (message_id) REFERENCES messages(id) ON DELETE CASCADE;
FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
PRIMARY KEY (id);
```

Indexes:

```sql
CREATE INDEX delivery_reconciliation_events_message_idx ON public.delivery_reconciliation_events USING btree (org_id, message_id, created_at DESC);
CREATE UNIQUE INDEX delivery_reconciliation_events_pkey ON public.delivery_reconciliation_events USING btree (id);
```

## drafts

RLS enabled: **false**.

Actual non-test source references: [internal/assistant/repository.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/assistant/repository.go), [internal/inbox/replies.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/replies.go), [internal/inbox/automatic_replies.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/automatic_replies.go), [internal/inbox/outbound.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/outbound.go), [internal/httpapi/assistant.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/assistant.go), [internal/httpapi/workflow_generation.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/workflow_generation.go), [internal/httpapi/contracts.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/contracts.go), [internal/httpapi/routes.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/routes.go), [internal/httpapi/conversations.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/conversations.go), [internal/knowledge/repository.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/knowledge/repository.go), [internal/analytics/repository.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/analytics/repository.go), [services/api/main.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/services/api/main.go), [workers/worker/main.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/workers/worker/main.go)

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `uuid / uuid` | NO | `gen_random_uuid()` |
| `org_id` | `uuid / uuid` | NO | `—` |
| `conversation_id` | `uuid / uuid` | NO | `—` |
| `channel` | `text / text` | NO | `—` |
| `kind` | `text / text` | NO | `'reply'::text` |
| `status` | `text / text` | NO | `'proposed'::text` |
| `subject` | `text / text` | NO | `''::text` |
| `body_text` | `text / text` | NO | `—` |
| `body_html` | `text / text` | YES | `—` |
| `recipients` | `jsonb / jsonb` | NO | `'{}'::jsonb` |
| `source` | `text / text` | NO | `'agent'::text` |
| `category` | `text / text` | YES | `—` |
| `confidence` | `numeric / numeric` | YES | `—` |
| `rationale` | `text / text` | NO | `''::text` |
| `unanswered_questions` | `ARRAY / _text` | NO | `ARRAY[]::text[]` |
| `created_by` | `uuid / uuid` | YES | `—` |
| `reviewed_by` | `uuid / uuid` | YES | `—` |
| `reviewed_at` | `timestamp with time zone / timestamptz` | YES | `—` |
| `rejection_reason` | `text / text` | YES | `—` |
| `sent_message_id` | `uuid / uuid` | YES | `—` |
| `content_hash` | `text / text` | NO | `—` |
| `created_at` | `timestamp with time zone / timestamptz` | NO | `now()` |
| `updated_at` | `timestamp with time zone / timestamptz` | NO | `now()` |
| `source_message_id` | `uuid / uuid` | YES | `—` |
| `knowledge_context` | `jsonb / jsonb` | NO | `'[]'::jsonb` |
| `reply_intent` | `text / text` | NO | `'review'::text` |
| `auto_reply_state` | `text / text` | NO | `'not_applicable'::text` |
| `auto_request_id` | `uuid / uuid` | YES | `—` |

Constraints:

```sql
CHECK (((auto_reply_state <> ALL (ARRAY['queued'::text, 'sending'::text])) OR (status = 'proposed'::text)));
CHECK (((auto_reply_state <> ALL (ARRAY['queued'::text, 'sending'::text, 'sent'::text])) OR (auto_request_id IS NOT NULL)));
CHECK (((auto_reply_state <> 'sent'::text) OR ((status = 'sent'::text) AND (sent_message_id IS NOT NULL))));
CHECK ((auto_reply_state = ANY (ARRAY['not_applicable'::text, 'queued'::text, 'sending'::text, 'sent'::text, 'failed'::text, 'unknown'::text, 'skipped'::text])));
CHECK (((auto_reply_state <> 'unknown'::text) OR (status = 'cancelled'::text)));
CHECK ((btrim(body_text) <> ''::text));
CHECK ((channel = ANY (ARRAY['email'::text, 'whatsapp'::text])));
CHECK (((confidence IS NULL) OR ((confidence >= (0)::numeric) AND (confidence <= (1)::numeric))));
CHECK ((content_hash ~ '^[a-f0-9]{64}$'::text));
CHECK ((kind = ANY (ARRAY['reply'::text, 'new_message'::text, 'document_change'::text])));
CHECK ((jsonb_typeof(knowledge_context) = 'array'::text));
CHECK ((reply_intent = ANY (ARRAY['answer'::text, 'clarification'::text, 'team_followup'::text, 'review'::text])));
CHECK (((status <> ALL (ARRAY['approved'::text, 'rejected'::text])) OR ((reviewed_by IS NOT NULL) AND (reviewed_at IS NOT NULL))));
CHECK (((status <> 'sent'::text) OR (sent_message_id IS NOT NULL)));
CHECK ((source = ANY (ARRAY['agent'::text, 'human'::text, 'agent_edited_by_human'::text])));
CHECK ((status = ANY (ARRAY['proposed'::text, 'pending_approval'::text, 'approved'::text, 'edited'::text, 'rejected'::text, 'sent'::text, 'cancelled'::text, 'stale'::text])));
FOREIGN KEY (conversation_id) REFERENCES conversations(id) ON DELETE CASCADE;
FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE SET NULL;
FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
FOREIGN KEY (reviewed_by) REFERENCES users(id) ON DELETE SET NULL;
FOREIGN KEY (sent_message_id) REFERENCES messages(id) ON DELETE SET NULL;
FOREIGN KEY (source_message_id) REFERENCES messages(id) ON DELETE SET NULL;
PRIMARY KEY (id);
UNIQUE (auto_request_id);
```

Indexes:

```sql
CREATE INDEX drafts_auto_reply_queue_idx ON public.drafts USING btree (created_at, id) WHERE (auto_reply_state = 'queued'::text);
CREATE UNIQUE INDEX drafts_auto_request_id_key ON public.drafts USING btree (auto_request_id);
CREATE INDEX drafts_conversation_idx ON public.drafts USING btree (conversation_id, created_at DESC);
CREATE UNIQUE INDEX drafts_pkey ON public.drafts USING btree (id);
CREATE INDEX drafts_queue_idx ON public.drafts USING btree (org_id, status, created_at DESC);
CREATE INDEX drafts_reviewer_idx ON public.drafts USING btree (reviewed_by) WHERE (reviewed_by IS NOT NULL);
CREATE INDEX drafts_sent_message_idx ON public.drafts USING btree (sent_message_id) WHERE (sent_message_id IS NOT NULL);
CREATE UNIQUE INDEX drafts_source_message_key ON public.drafts USING btree (source_message_id) WHERE (source_message_id IS NOT NULL);
```

Triggers:

```sql
CREATE TRIGGER drafts_set_updated_at BEFORE UPDATE ON public.drafts FOR EACH ROW EXECUTE FUNCTION set_updated_at();
```

## email_reply_templates

RLS enabled: **false**.

Actual non-test source references: [internal/httpapi/email_reply_templates.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/email_reply_templates.go)

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `uuid / uuid` | NO | `gen_random_uuid()` |
| `org_id` | `uuid / uuid` | NO | `—` |
| `label` | `USER-DEFINED / citext` | NO | `—` |
| `subject` | `text / text` | NO | `''::text` |
| `body_text` | `text / text` | NO | `—` |
| `created_by` | `uuid / uuid` | YES | `—` |
| `created_at` | `timestamp with time zone / timestamptz` | NO | `now()` |
| `updated_at` | `timestamp with time zone / timestamptz` | NO | `now()` |

Constraints:

```sql
CHECK (((char_length(TRIM(BOTH FROM body_text)) >= 1) AND (char_length(TRIM(BOTH FROM body_text)) <= 10000)));
CHECK (((char_length(TRIM(BOTH FROM (label)::text)) >= 1) AND (char_length(TRIM(BOTH FROM (label)::text)) <= 120)));
CHECK ((char_length(subject) <= 998));
FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE SET NULL;
FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
PRIMARY KEY (id);
UNIQUE (org_id, label);
```

Indexes:

```sql
CREATE INDEX email_reply_templates_org_label_idx ON public.email_reply_templates USING btree (org_id, label);
CREATE UNIQUE INDEX email_reply_templates_org_label_key ON public.email_reply_templates USING btree (org_id, label);
CREATE UNIQUE INDEX email_reply_templates_pkey ON public.email_reply_templates USING btree (id);
```

Triggers:

```sql
CREATE TRIGGER email_reply_templates_set_updated_at BEFORE UPDATE ON public.email_reply_templates FOR EACH ROW EXECUTE FUNCTION set_updated_at();
```

## escalation_rules

RLS enabled: **false**.

Actual non-test source references: [internal/inbox/escalation.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/escalation.go), [internal/httpapi/escalation.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/escalation.go), [internal/httpapi/escalations_queue.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/escalations_queue.go)

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `uuid / uuid` | NO | `gen_random_uuid()` |
| `org_id` | `uuid / uuid` | NO | `—` |
| `name` | `text / text` | NO | `—` |
| `match_text` | `text / text` | NO | `—` |
| `assigned_user_id` | `uuid / uuid` | YES | `—` |
| `priority` | `smallint / int2` | NO | `100` |
| `enabled` | `boolean / bool` | NO | `true` |
| `created_at` | `timestamp with time zone / timestamptz` | NO | `now()` |
| `updated_at` | `timestamp with time zone / timestamptz` | NO | `now()` |
| `sla_minutes` | `integer / int4` | NO | `0` |

Constraints:

```sql
CHECK (((char_length(TRIM(BOTH FROM match_text)) >= 1) AND (char_length(TRIM(BOTH FROM match_text)) <= 200)));
CHECK (((char_length(TRIM(BOTH FROM name)) >= 1) AND (char_length(TRIM(BOTH FROM name)) <= 120)));
CHECK (((priority >= 0) AND (priority <= 1000)));
CHECK (((sla_minutes >= 0) AND (sla_minutes <= 10080)));
FOREIGN KEY (org_id, assigned_user_id) REFERENCES organization_memberships(org_id, user_id) ON DELETE SET NULL (assigned_user_id);
FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
PRIMARY KEY (id);
UNIQUE (org_id, name);
```

Indexes:

```sql
CREATE INDEX escalation_rules_enabled_priority_idx ON public.escalation_rules USING btree (org_id, priority DESC, created_at) WHERE enabled;
CREATE UNIQUE INDEX escalation_rules_org_name_key ON public.escalation_rules USING btree (org_id, name);
CREATE UNIQUE INDEX escalation_rules_pkey ON public.escalation_rules USING btree (id);
```

Triggers:

```sql
CREATE TRIGGER escalation_rules_set_updated_at BEFORE UPDATE ON public.escalation_rules FOR EACH ROW EXECUTE FUNCTION set_updated_at();
```

## knowledge_events

RLS enabled: **false**.

Actual non-test source references: [internal/knowledge/repository.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/knowledge/repository.go)

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `uuid / uuid` | NO | `gen_random_uuid()` |
| `org_id` | `uuid / uuid` | NO | `—` |
| `item_id` | `uuid / uuid` | NO | `—` |
| `actor_user_id` | `uuid / uuid` | YES | `—` |
| `kind` | `text / text` | NO | `—` |
| `details` | `jsonb / jsonb` | NO | `'{}'::jsonb` |
| `created_at` | `timestamp with time zone / timestamptz` | NO | `now()` |

Constraints:

```sql
CHECK ((kind = ANY (ARRAY['created'::text, 'edited'::text, 'published'::text, 'archived'::text, 'superseded'::text])));
FOREIGN KEY (actor_user_id) REFERENCES users(id) ON DELETE SET NULL;
FOREIGN KEY (item_id, org_id) REFERENCES knowledge_items(id, org_id) ON DELETE CASCADE;
FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
PRIMARY KEY (id);
```

Indexes:

```sql
CREATE INDEX knowledge_events_item_idx ON public.knowledge_events USING btree (org_id, item_id, created_at DESC);
CREATE UNIQUE INDEX knowledge_events_pkey ON public.knowledge_events USING btree (id);
```

## knowledge_items

RLS enabled: **false**.

Actual non-test source references: [internal/assistant/repository.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/assistant/repository.go), [internal/knowledge/repository.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/knowledge/repository.go)

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `uuid / uuid` | NO | `gen_random_uuid()` |
| `org_id` | `uuid / uuid` | NO | `—` |
| `series_id` | `uuid / uuid` | NO | `gen_random_uuid()` |
| `version` | `integer / int4` | NO | `1` |
| `supersedes_id` | `uuid / uuid` | YES | `—` |
| `kind` | `text / text` | NO | `'faq'::text` |
| `title` | `text / text` | NO | `—` |
| `body` | `text / text` | NO | `—` |
| `source_label` | `text / text` | NO | `''::text` |
| `source_url` | `text / text` | NO | `''::text` |
| `tags` | `ARRAY / _text` | NO | `ARRAY[]::text[]` |
| `status` | `text / text` | NO | `'draft'::text` |
| `approved_by` | `uuid / uuid` | YES | `—` |
| `approved_at` | `timestamp with time zone / timestamptz` | YES | `—` |
| `expires_at` | `timestamp with time zone / timestamptz` | YES | `—` |
| `search_tsv` | `tsvector / tsvector` | NO | `''::tsvector` |
| `created_by` | `uuid / uuid` | YES | `—` |
| `created_at` | `timestamp with time zone / timestamptz` | NO | `now()` |
| `updated_at` | `timestamp with time zone / timestamptz` | NO | `now()` |

Constraints:

```sql
CHECK (((status <> 'published'::text) OR ((approved_by IS NOT NULL) AND (approved_at IS NOT NULL))));
CHECK (((char_length(TRIM(BOTH FROM body)) >= 1) AND (char_length(TRIM(BOTH FROM body)) <= 12000)));
CHECK ((kind = ANY (ARRAY['faq'::text, 'policy'::text, 'pricing'::text, 'product'::text, 'service'::text, 'hours'::text, 'other'::text])));
CHECK ((char_length(source_label) <= 160));
CHECK ((char_length(source_url) <= 2000));
CHECK ((status = ANY (ARRAY['draft'::text, 'published'::text, 'archived'::text])));
CHECK (((char_length(TRIM(BOTH FROM title)) >= 1) AND (char_length(TRIM(BOTH FROM title)) <= 200)));
CHECK ((version > 0));
CHECK (((supersedes_id IS NULL) OR (supersedes_id <> id)));
FOREIGN KEY (approved_by) REFERENCES users(id) ON DELETE SET NULL;
FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE SET NULL;
FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
FOREIGN KEY (supersedes_id, org_id) REFERENCES knowledge_items(id, org_id) ON DELETE CASCADE;
PRIMARY KEY (id);
UNIQUE (id, org_id);
UNIQUE (org_id, series_id, version);
```

Indexes:

```sql
CREATE UNIQUE INDEX knowledge_id_org_key ON public.knowledge_items USING btree (id, org_id);
CREATE UNIQUE INDEX knowledge_items_pkey ON public.knowledge_items USING btree (id);
CREATE UNIQUE INDEX knowledge_one_child_version_idx ON public.knowledge_items USING btree (org_id, supersedes_id) WHERE (supersedes_id IS NOT NULL);
CREATE UNIQUE INDEX knowledge_one_published_version_idx ON public.knowledge_items USING btree (org_id, series_id) WHERE (status = 'published'::text);
CREATE INDEX knowledge_org_status_idx ON public.knowledge_items USING btree (org_id, status, kind, updated_at DESC);
CREATE INDEX knowledge_search_idx ON public.knowledge_items USING gin (search_tsv);
CREATE UNIQUE INDEX knowledge_version_key ON public.knowledge_items USING btree (org_id, series_id, version);
```

Triggers:

```sql
CREATE TRIGGER knowledge_items_build_search_vector BEFORE INSERT OR UPDATE OF title, body, tags ON public.knowledge_items FOR EACH ROW EXECUTE FUNCTION knowledge_items_build_search_vector();
CREATE TRIGGER knowledge_items_set_updated_at BEFORE UPDATE ON public.knowledge_items FOR EACH ROW EXECUTE FUNCTION set_updated_at();
```

## lead_events

RLS enabled: **false**.

Actual non-test source references: [internal/leads/postgres_repository.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/leads/postgres_repository.go), [internal/workflows/runtime.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/workflows/runtime.go)

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `uuid / uuid` | NO | `gen_random_uuid()` |
| `org_id` | `uuid / uuid` | NO | `—` |
| `lead_id` | `uuid / uuid` | NO | `—` |
| `actor_user_id` | `uuid / uuid` | YES | `—` |
| `kind` | `text / text` | NO | `—` |
| `from_stage` | `text / text` | YES | `—` |
| `to_stage` | `text / text` | YES | `—` |
| `details` | `jsonb / jsonb` | NO | `'{}'::jsonb` |
| `created_at` | `timestamp with time zone / timestamptz` | NO | `now()` |

Constraints:

```sql
CHECK (((from_stage IS NULL) OR (from_stage = ANY (ARRAY['new'::text, 'qualified'::text, 'proposal'::text, 'negotiation'::text, 'won'::text, 'lost'::text]))));
CHECK ((kind = ANY (ARRAY['created'::text, 'stage_changed'::text, 'details_changed'::text, 'owner_changed'::text])));
CHECK (((to_stage IS NULL) OR (to_stage = ANY (ARRAY['new'::text, 'qualified'::text, 'proposal'::text, 'negotiation'::text, 'won'::text, 'lost'::text]))));
FOREIGN KEY (actor_user_id) REFERENCES users(id) ON DELETE SET NULL;
FOREIGN KEY (lead_id) REFERENCES leads(id) ON DELETE CASCADE;
FOREIGN KEY (lead_id, org_id) REFERENCES leads(id, org_id) ON DELETE CASCADE;
FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
PRIMARY KEY (id);
```

Indexes:

```sql
CREATE INDEX lead_events_lead_idx ON public.lead_events USING btree (org_id, lead_id, created_at DESC);
CREATE UNIQUE INDEX lead_events_pkey ON public.lead_events USING btree (id);
```

## leads

RLS enabled: **false**.

Actual non-test source references: [internal/leads/service.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/leads/service.go), [internal/leads/postgres_repository.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/leads/postgres_repository.go), [internal/workflows/runtime.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/workflows/runtime.go), [internal/httpapi/server.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/server.go), [internal/httpapi/leads.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/leads.go), [internal/httpapi/routes.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/routes.go), [internal/analytics/repository.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/analytics/repository.go)

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `uuid / uuid` | NO | `gen_random_uuid()` |
| `org_id` | `uuid / uuid` | NO | `—` |
| `title` | `text / text` | NO | `—` |
| `contact_name` | `text / text` | NO | `''::text` |
| `contact_email` | `USER-DEFINED / citext` | NO | `''::citext` |
| `company` | `text / text` | NO | `''::text` |
| `value_minor` | `bigint / int8` | YES | `—` |
| `currency` | `character / bpchar` | NO | `'USD'::bpchar` |
| `stage` | `text / text` | NO | `'new'::text` |
| `owner_user_id` | `uuid / uuid` | YES | `—` |
| `conversation_id` | `uuid / uuid` | YES | `—` |
| `next_step` | `text / text` | NO | `''::text` |
| `follow_up_at` | `timestamp with time zone / timestamptz` | YES | `—` |
| `loss_reason` | `text / text` | NO | `''::text` |
| `created_by` | `uuid / uuid` | YES | `—` |
| `created_at` | `timestamp with time zone / timestamptz` | NO | `now()` |
| `updated_at` | `timestamp with time zone / timestamptz` | NO | `now()` |
| `closed_at` | `timestamp with time zone / timestamptz` | YES | `—` |

Constraints:

```sql
CHECK ((char_length(company) <= 160));
CHECK ((char_length((contact_email)::text) <= 320));
CHECK ((char_length(contact_name) <= 160));
CHECK ((currency ~ '^[A-Z]{3}$'::text));
CHECK ((char_length(loss_reason) <= 500));
CHECK (((stage <> 'lost'::text) OR (char_length(TRIM(BOTH FROM loss_reason)) > 0)));
CHECK ((char_length(next_step) <= 500));
CHECK ((stage = ANY (ARRAY['new'::text, 'qualified'::text, 'proposal'::text, 'negotiation'::text, 'won'::text, 'lost'::text])));
CHECK (((stage = ANY (ARRAY['won'::text, 'lost'::text])) = (closed_at IS NOT NULL)));
CHECK (((char_length(TRIM(BOTH FROM title)) >= 1) AND (char_length(TRIM(BOTH FROM title)) <= 200)));
CHECK (((value_minor IS NULL) OR (value_minor >= 0)));
FOREIGN KEY (conversation_id, org_id) REFERENCES conversations(id, org_id) ON DELETE RESTRICT;
FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE SET NULL;
FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
FOREIGN KEY (owner_user_id) REFERENCES users(id) ON DELETE SET NULL;
PRIMARY KEY (id);
UNIQUE (id, org_id);
```

Indexes:

```sql
CREATE UNIQUE INDEX leads_conversation_active_key ON public.leads USING btree (org_id, conversation_id) WHERE ((conversation_id IS NOT NULL) AND (stage <> ALL (ARRAY['won'::text, 'lost'::text])));
CREATE INDEX leads_follow_up_idx ON public.leads USING btree (org_id, follow_up_at) WHERE ((follow_up_at IS NOT NULL) AND (closed_at IS NULL));
CREATE UNIQUE INDEX leads_id_org_key ON public.leads USING btree (id, org_id);
CREATE INDEX leads_owner_idx ON public.leads USING btree (org_id, owner_user_id, stage) WHERE (owner_user_id IS NOT NULL);
CREATE INDEX leads_pipeline_idx ON public.leads USING btree (org_id, stage, updated_at DESC);
CREATE UNIQUE INDEX leads_pkey ON public.leads USING btree (id);
```

Triggers:

```sql
CREATE TRIGGER leads_set_updated_at BEFORE UPDATE ON public.leads FOR EACH ROW EXECUTE FUNCTION set_updated_at();
```

## message_attachments

RLS enabled: **false**.

Actual non-test source references: [internal/inbox/replies.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/replies.go), [internal/inbox/attachments.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/attachments.go), [internal/httpapi/attachments.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/attachments.go), [internal/httpapi/conversations.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/conversations.go)

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `uuid / uuid` | NO | `gen_random_uuid()` |
| `org_id` | `uuid / uuid` | NO | `—` |
| `conversation_id` | `uuid / uuid` | NO | `—` |
| `message_id` | `uuid / uuid` | YES | `—` |
| `storage_key` | `uuid / uuid` | YES | `—` |
| `filename` | `text / text` | NO | `—` |
| `content_type` | `text / text` | NO | `'application/octet-stream'::text` |
| `size_bytes` | `bigint / int8` | NO | `0` |
| `checksum_sha256` | `text / text` | YES | `—` |
| `inline_display` | `boolean / bool` | NO | `false` |
| `status` | `text / text` | NO | `—` |
| `failure_detail` | `text / text` | YES | `—` |
| `uploaded_by` | `uuid / uuid` | YES | `—` |
| `expires_at` | `timestamp with time zone / timestamptz` | YES | `—` |
| `created_at` | `timestamp with time zone / timestamptz` | NO | `now()` |

Constraints:

```sql
CHECK (((checksum_sha256 IS NULL) OR (checksum_sha256 ~ '^[0-9a-f]{64}$'::text)));
CHECK (((char_length(TRIM(BOTH FROM filename)) >= 1) AND (char_length(TRIM(BOTH FROM filename)) <= 255)));
CHECK ((size_bytes >= 0));
CHECK ((((status = ANY (ARRAY['staged'::text, 'sending'::text])) AND (message_id IS NULL) AND (storage_key IS NOT NULL) AND (uploaded_by IS NOT NULL) AND (expires_at IS NOT NULL)) OR ((status <> ALL (ARRAY['staged'::text, 'sending'::text])) AND (message_id IS NOT NULL) AND (expires_at IS NULL))));
CHECK ((status = ANY (ARRAY['staged'::text, 'sending'::text, 'stored'::text, 'failed'::text, 'too_large'::text])));
CHECK (((status = ANY (ARRAY['staged'::text, 'sending'::text, 'stored'::text])) = ((storage_key IS NOT NULL) AND (checksum_sha256 IS NOT NULL))));
FOREIGN KEY (conversation_id, org_id) REFERENCES conversations(id, org_id) ON DELETE CASCADE;
FOREIGN KEY (message_id, org_id) REFERENCES messages(id, org_id) ON DELETE CASCADE;
FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
FOREIGN KEY (org_id, uploaded_by) REFERENCES organization_memberships(org_id, user_id) ON DELETE CASCADE;
PRIMARY KEY (id);
UNIQUE (storage_key);
```

Indexes:

```sql
CREATE INDEX message_attachments_message_idx ON public.message_attachments USING btree (org_id, message_id) WHERE (message_id IS NOT NULL);
CREATE UNIQUE INDEX message_attachments_pkey ON public.message_attachments USING btree (id);
CREATE INDEX message_attachments_staged_expiry_idx ON public.message_attachments USING btree (expires_at) WHERE (status = 'staged'::text);
CREATE UNIQUE INDEX message_attachments_storage_key_key ON public.message_attachments USING btree (storage_key);
```

## message_templates

RLS enabled: **false**.

Actual non-test source references: [internal/httpapi/replies.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/replies.go), [internal/httpapi/templates.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/templates.go)

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `uuid / uuid` | NO | `gen_random_uuid()` |
| `org_id` | `uuid / uuid` | NO | `—` |
| `account_id` | `uuid / uuid` | NO | `—` |
| `label` | `text / text` | NO | `—` |
| `provider_template_name` | `text / text` | NO | `—` |
| `language` | `text / text` | NO | `—` |
| `body_parameter_count` | `smallint / int2` | NO | `0` |
| `created_at` | `timestamp with time zone / timestamptz` | NO | `now()` |
| `updated_at` | `timestamp with time zone / timestamptz` | NO | `now()` |

Constraints:

```sql
CHECK (((body_parameter_count >= 0) AND (body_parameter_count <= 20)));
CHECK (((char_length(TRIM(BOTH FROM label)) >= 1) AND (char_length(TRIM(BOTH FROM label)) <= 120)));
CHECK ((language ~ '^[a-z]{2,3}_[A-Z]{2}$'::text));
CHECK ((provider_template_name ~ '^[a-z0-9_]+$'::text));
FOREIGN KEY (account_id) REFERENCES channel_accounts(id) ON DELETE CASCADE;
FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
PRIMARY KEY (id);
UNIQUE (org_id, account_id, provider_template_name, language);
```

Indexes:

```sql
CREATE INDEX message_templates_org_account_idx ON public.message_templates USING btree (org_id, account_id, label);
CREATE UNIQUE INDEX message_templates_org_account_name_language_key ON public.message_templates USING btree (org_id, account_id, provider_template_name, language);
CREATE UNIQUE INDEX message_templates_pkey ON public.message_templates USING btree (id);
```

Triggers:

```sql
CREATE TRIGGER message_templates_set_updated_at BEFORE UPDATE ON public.message_templates FOR EACH ROW EXECUTE FUNCTION set_updated_at();
```

## messages

RLS enabled: **false**.

Actual non-test source references: [internal/assistant/service.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/assistant/service.go), [internal/assistant/openai.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/assistant/openai.go), [internal/assistant/repository.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/assistant/repository.go), [internal/inbox/whatsapp.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/whatsapp.go), [internal/inbox/replies.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/replies.go), [internal/inbox/email.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/email.go), [internal/inbox/automatic_replies.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/automatic_replies.go), [internal/inbox/outbound.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/outbound.go), [internal/inbox/customers.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/customers.go), [internal/workflowbuilder/builder.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/workflowbuilder/builder.go), [internal/contacts/postgres_repository.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/contacts/postgres_repository.go), [internal/platform/config/config.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/platform/config/config.go), [internal/platform/observability/observability.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/platform/observability/observability.go), [internal/platform/ids/ids.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/platform/ids/ids.go), [internal/workflows/runtime.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/workflows/runtime.go), [internal/workflows/retry.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/workflows/retry.go), [internal/httpapi/reconciliation.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/reconciliation.go), [internal/httpapi/assistant.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/assistant.go), [internal/httpapi/health.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/health.go), [internal/httpapi/escalations_queue.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/escalations_queue.go), [internal/httpapi/contracts.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/contracts.go), [internal/httpapi/routes.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/routes.go), [internal/httpapi/conversations.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/conversations.go), [internal/httpapi/manual_escalation.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/manual_escalation.go), [internal/integrations/messaging/messaging.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/integrations/messaging/messaging.go), [internal/integrations/messaging/whatsappcloud/webhook.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/integrations/messaging/whatsappcloud/webhook.go), [internal/integrations/messaging/whatsappcloud/whatsappcloud.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/integrations/messaging/whatsappcloud/whatsappcloud.go), [internal/integrations/messaging/whatsappcloud/send.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/integrations/messaging/whatsappcloud/send.go), [internal/integrations/messaging/whatsappcloud/settings.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/integrations/messaging/whatsappcloud/settings.go), [internal/integrations/email/email.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/integrations/email/email.go), [internal/integrations/email/imapsmtp/transport.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/integrations/email/imapsmtp/transport.go), [internal/integrations/email/imapsmtp/sync.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/integrations/email/imapsmtp/sync.go), [internal/integrations/email/imapsmtp/settings.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/integrations/email/imapsmtp/settings.go), [internal/integrations/email/imapsmtp/emersion.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/integrations/email/imapsmtp/emersion.go), [internal/integrations/email/imapsmtp/imapsmtp.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/integrations/email/imapsmtp/imapsmtp.go), [internal/integrations/email/imapsmtp/cursor.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/integrations/email/imapsmtp/cursor.go), [internal/integrations/email/imapsmtp/parse.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/integrations/email/imapsmtp/parse.go), [internal/webhooks/whatsapp/handler.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/webhooks/whatsapp/handler.go), [internal/analytics/repository.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/analytics/repository.go), [services/api/main.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/services/api/main.go), [workers/worker/main.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/workers/worker/main.go)

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `uuid / uuid` | NO | `gen_random_uuid()` |
| `org_id` | `uuid / uuid` | NO | `—` |
| `conversation_id` | `uuid / uuid` | NO | `—` |
| `account_id` | `uuid / uuid` | NO | `—` |
| `direction` | `text / text` | NO | `—` |
| `channel` | `text / text` | NO | `—` |
| `provider_message_id` | `text / text` | YES | `—` |
| `internet_message_id` | `text / text` | YES | `—` |
| `in_reply_to` | `text / text` | YES | `—` |
| `thread_references` | `ARRAY / _text` | NO | `ARRAY[]::text[]` |
| `headers` | `jsonb / jsonb` | NO | `'{}'::jsonb` |
| `from_addr` | `USER-DEFINED / citext` | YES | `—` |
| `from_name` | `text / text` | NO | `''::text` |
| `to_addrs` | `ARRAY / _citext` | NO | `ARRAY[]::citext[]` |
| `cc_addrs` | `ARRAY / _citext` | NO | `ARRAY[]::citext[]` |
| `subject` | `text / text` | NO | `''::text` |
| `body_text` | `text / text` | NO | `''::text` |
| `body_html` | `text / text` | YES | `—` |
| `body_truncated` | `boolean / bool` | NO | `false` |
| `text_truncated_at` | `integer / int4` | YES | `—` |
| `delivery_status` | `text / text` | YES | `—` |
| `delivery_detail` | `text / text` | YES | `—` |
| `delivery_checked_at` | `timestamp with time zone / timestamptz` | YES | `—` |
| `reconcile_required` | `boolean / bool` | NO | `false` |
| `provider_error_code` | `text / text` | YES | `—` |
| `ai_generated` | `boolean / bool` | NO | `false` |
| `sent_at` | `timestamp with time zone / timestamptz` | NO | `—` |
| `received_at` | `timestamp with time zone / timestamptz` | NO | `now()` |
| `created_at` | `timestamp with time zone / timestamptz` | NO | `now()` |
| `updated_at` | `timestamp with time zone / timestamptz` | NO | `now()` |
| `template_name` | `text / text` | YES | `—` |
| `client_request_id` | `uuid / uuid` | YES | `—` |

Constraints:

```sql
CHECK ((channel = ANY (ARRAY['email'::text, 'whatsapp'::text])));
CHECK ((delivery_status = ANY (ARRAY['queued'::text, 'submitted'::text, 'accepted_by_provider'::text, 'delivered'::text, 'read'::text, 'bounced'::text, 'failed'::text, 'unknown'::text])));
CHECK ((direction = ANY (ARRAY['inbound'::text, 'outbound'::text])));
CHECK (((direction <> 'inbound'::text) OR (delivery_status IS NULL)));
CHECK (((direction <> 'outbound'::text) OR (delivery_status IS NOT NULL)));
CHECK (((text_truncated_at IS NULL) OR (text_truncated_at >= 0)));
FOREIGN KEY (conversation_id, org_id, account_id) REFERENCES conversations(id, org_id, account_id) ON DELETE CASCADE;
FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
PRIMARY KEY (id);
UNIQUE (id, org_id);
UNIQUE (account_id, provider_message_id);
```

Indexes:

```sql
CREATE UNIQUE INDEX messages_client_request_key ON public.messages USING btree (org_id, client_request_id) WHERE (client_request_id IS NOT NULL);
CREATE INDEX messages_conversation_account_org_idx ON public.messages USING btree (conversation_id, org_id, account_id);
CREATE INDEX messages_conversation_idx ON public.messages USING btree (conversation_id, sent_at);
CREATE UNIQUE INDEX messages_id_org_key ON public.messages USING btree (id, org_id);
CREATE INDEX messages_in_reply_to_idx ON public.messages USING btree (org_id, in_reply_to) WHERE (in_reply_to IS NOT NULL);
CREATE INDEX messages_org_time_idx ON public.messages USING btree (org_id, received_at DESC);
CREATE UNIQUE INDEX messages_pkey ON public.messages USING btree (id);
CREATE UNIQUE INDEX messages_provider_id_key ON public.messages USING btree (account_id, provider_message_id);
CREATE INDEX messages_queued_idx ON public.messages USING btree (created_at) WHERE ((direction = 'outbound'::text) AND (delivery_status = 'queued'::text));
CREATE INDEX messages_reconcile_idx ON public.messages USING btree (received_at) WHERE reconcile_required;
CREATE INDEX messages_thread_lookup_idx ON public.messages USING btree (org_id, internet_message_id) WHERE (internet_message_id IS NOT NULL);
CREATE INDEX messages_thread_references_idx ON public.messages USING gin (thread_references);
```

Triggers:

```sql
CREATE TRIGGER messages_set_updated_at BEFORE UPDATE ON public.messages FOR EACH ROW EXECUTE FUNCTION set_updated_at();
```

## notifications

RLS enabled: **false**.

Actual non-test source references: [internal/inbox/notification_repository.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/notification_repository.go), [internal/inbox/notifications.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/notifications.go), [internal/httpapi/notifications.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/notifications.go), [internal/httpapi/routes.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/routes.go), [internal/integrations/messaging/whatsappcloud/whatsappcloud.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/integrations/messaging/whatsappcloud/whatsappcloud.go), [workers/worker/main.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/workers/worker/main.go)

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `uuid / uuid` | NO | `gen_random_uuid()` |
| `org_id` | `uuid / uuid` | NO | `—` |
| `user_id` | `uuid / uuid` | NO | `—` |
| `conversation_id` | `uuid / uuid` | NO | `—` |
| `notification_key` | `text / text` | NO | `—` |
| `title` | `text / text` | NO | `—` |
| `body` | `text / text` | NO | `—` |
| `read_at` | `timestamp with time zone / timestamptz` | YES | `—` |
| `created_at` | `timestamp with time zone / timestamptz` | NO | `now()` |

Constraints:

```sql
CHECK (((char_length(TRIM(BOTH FROM body)) >= 1) AND (char_length(TRIM(BOTH FROM body)) <= 1000)));
CHECK (((char_length(TRIM(BOTH FROM title)) >= 1) AND (char_length(TRIM(BOTH FROM title)) <= 160)));
FOREIGN KEY (conversation_id) REFERENCES conversations(id) ON DELETE CASCADE;
FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE;
FOREIGN KEY (org_id, user_id) REFERENCES organization_memberships(org_id, user_id) ON DELETE CASCADE;
PRIMARY KEY (id);
UNIQUE (org_id, user_id, notification_key);
```

Indexes:

```sql
CREATE UNIQUE INDEX notifications_org_user_key ON public.notifications USING btree (org_id, user_id, notification_key);
CREATE UNIQUE INDEX notifications_pkey ON public.notifications USING btree (id);
CREATE INDEX notifications_user_unread_idx ON public.notifications USING btree (org_id, user_id, created_at DESC) WHERE (read_at IS NULL);
```

## organization_memberships

RLS enabled: **false**.

Actual non-test source references: [internal/inbox/escalation.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/escalation.go), [internal/inbox/notifications.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/notifications.go), [internal/identity/repository.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/identity/repository.go), [internal/leads/postgres_repository.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/leads/postgres_repository.go), [internal/workflows/management_repository.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/workflows/management_repository.go), [internal/workflows/runtime.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/workflows/runtime.go), [internal/httpapi/escalation.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/escalation.go), [internal/httpapi/workflow_generation.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/workflow_generation.go), [internal/httpapi/conversations.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/conversations.go), [internal/httpapi/manual_escalation.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/manual_escalation.go)

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `uuid / uuid` | NO | `gen_random_uuid()` |
| `org_id` | `uuid / uuid` | NO | `—` |
| `user_id` | `uuid / uuid` | NO | `—` |
| `role` | `text / text` | NO | `'agent'::text` |
| `status` | `text / text` | NO | `'active'::text` |
| `invited_by` | `uuid / uuid` | YES | `—` |
| `created_at` | `timestamp with time zone / timestamptz` | NO | `now()` |
| `updated_at` | `timestamp with time zone / timestamptz` | NO | `now()` |

Constraints:

```sql
CHECK ((role = ANY (ARRAY['owner'::text, 'admin'::text, 'agent'::text])));
CHECK ((status = ANY (ARRAY['invited'::text, 'active'::text, 'revoked'::text])));
FOREIGN KEY (invited_by) REFERENCES users(id) ON DELETE SET NULL;
FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE;
PRIMARY KEY (id);
UNIQUE (org_id, user_id);
```

Indexes:

```sql
CREATE UNIQUE INDEX organization_memberships_org_user_key ON public.organization_memberships USING btree (org_id, user_id);
CREATE UNIQUE INDEX organization_memberships_pkey ON public.organization_memberships USING btree (id);
CREATE INDEX organization_memberships_user_idx ON public.organization_memberships USING btree (user_id) WHERE (status = 'active'::text);
```

Triggers:

```sql
CREATE TRIGGER organization_memberships_set_updated_at BEFORE UPDATE ON public.organization_memberships FOR EACH ROW EXECUTE FUNCTION set_updated_at();
```

## organizations

RLS enabled: **false**.

Actual non-test source references: [internal/inbox/whatsapp.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/whatsapp.go), [internal/identity/domain.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/identity/domain.go), [internal/identity/service.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/identity/service.go), [internal/identity/repository.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/identity/repository.go)

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `uuid / uuid` | NO | `gen_random_uuid()` |
| `name` | `text / text` | NO | `—` |
| `slug` | `text / text` | NO | `—` |
| `timezone` | `text / text` | NO | `'UTC'::text` |
| `status` | `text / text` | NO | `'draft'::text` |
| `created_at` | `timestamp with time zone / timestamptz` | NO | `now()` |
| `updated_at` | `timestamp with time zone / timestamptz` | NO | `now()` |

Constraints:

```sql
CHECK (((char_length(name) >= 1) AND (char_length(name) <= 200)));
CHECK ((slug ~ '^[a-z0-9][a-z0-9-]{1,58}[a-z0-9]$'::text));
CHECK ((status = ANY (ARRAY['draft'::text, 'active'::text, 'suspended'::text, 'archived'::text])));
PRIMARY KEY (id);
UNIQUE (slug);
```

Indexes:

```sql
CREATE UNIQUE INDEX organizations_pkey ON public.organizations USING btree (id);
CREATE UNIQUE INDEX organizations_slug_key ON public.organizations USING btree (slug);
```

Triggers:

```sql
CREATE TRIGGER organizations_set_updated_at BEFORE UPDATE ON public.organizations FOR EACH ROW EXECUTE FUNCTION set_updated_at();
```

## provider_events

RLS enabled: **false**.

Actual non-test source references: [internal/inbox/whatsapp.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/whatsapp.go), [internal/integrations/messaging/messaging.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/integrations/messaging/messaging.go), [internal/integrations/messaging/whatsappcloud/webhook.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/integrations/messaging/whatsappcloud/webhook.go), [services/api/main.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/services/api/main.go)

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `uuid / uuid` | NO | `gen_random_uuid()` |
| `org_id` | `uuid / uuid` | NO | `—` |
| `account_id` | `uuid / uuid` | YES | `—` |
| `provider` | `text / text` | NO | `—` |
| `delivery_id` | `text / text` | NO | `—` |
| `event_type` | `text / text` | NO | `—` |
| `payload` | `jsonb / jsonb` | NO | `'{}'::jsonb` |
| `signature_verified` | `boolean / bool` | NO | `false` |
| `status` | `text / text` | NO | `'received'::text` |
| `attempts` | `integer / int4` | NO | `0` |
| `last_error` | `text / text` | YES | `—` |
| `received_at` | `timestamp with time zone / timestamptz` | NO | `now()` |
| `processed_at` | `timestamp with time zone / timestamptz` | YES | `—` |
| `created_at` | `timestamp with time zone / timestamptz` | NO | `now()` |
| `updated_at` | `timestamp with time zone / timestamptz` | NO | `now()` |

Constraints:

```sql
CHECK ((status = ANY (ARRAY['received'::text, 'processing'::text, 'processed'::text, 'failed'::text, 'ignored'::text])));
FOREIGN KEY (account_id, org_id) REFERENCES channel_accounts(id, org_id) ON DELETE SET NULL (account_id);
FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
PRIMARY KEY (id);
UNIQUE (org_id, provider, delivery_id);
```

Indexes:

```sql
CREATE INDEX provider_events_account_idx ON public.provider_events USING btree (account_id) WHERE (account_id IS NOT NULL);
CREATE INDEX provider_events_account_org_idx ON public.provider_events USING btree (account_id, org_id) WHERE (account_id IS NOT NULL);
CREATE UNIQUE INDEX provider_events_org_provider_delivery_key ON public.provider_events USING btree (org_id, provider, delivery_id);
CREATE INDEX provider_events_pending_idx ON public.provider_events USING btree (received_at) WHERE (status = 'received'::text);
CREATE UNIQUE INDEX provider_events_pkey ON public.provider_events USING btree (id);
```

Triggers:

```sql
CREATE TRIGGER provider_events_set_updated_at BEFORE UPDATE ON public.provider_events FOR EACH ROW EXECUTE FUNCTION set_updated_at();
```

## provider_sync_state

RLS enabled: **false**.

Actual non-test source references: [internal/inbox/email.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/email.go), [internal/httpapi/health.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/health.go), [internal/integrations/email/imapsmtp/cursor.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/integrations/email/imapsmtp/cursor.go)

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `uuid / uuid` | NO | `gen_random_uuid()` |
| `account_id` | `uuid / uuid` | NO | `—` |
| `org_id` | `uuid / uuid` | NO | `—` |
| `sync_scope` | `text / text` | NO | `—` |
| `last_sync_started_at` | `timestamp with time zone / timestamptz` | YES | `—` |
| `last_success_at` | `timestamp with time zone / timestamptz` | YES | `—` |
| `last_attempt_at` | `timestamp with time zone / timestamptz` | YES | `—` |
| `consecutive_failures` | `integer / int4` | NO | `0` |
| `status` | `text / text` | NO | `'unknown'::text` |
| `detail` | `text / text` | YES | `—` |
| `created_at` | `timestamp with time zone / timestamptz` | NO | `now()` |
| `updated_at` | `timestamp with time zone / timestamptz` | NO | `now()` |
| `cursor_value` | `text / text` | NO | `''::text` |

Constraints:

```sql
CHECK ((status = ANY (ARRAY['unknown'::text, 'healthy'::text, 'degraded'::text, 'error'::text, 'reauthorized'::text])));
FOREIGN KEY (account_id, org_id) REFERENCES channel_accounts(id, org_id) ON DELETE CASCADE;
FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
PRIMARY KEY (id);
UNIQUE (account_id, sync_scope);
```

Indexes:

```sql
CREATE INDEX provider_sync_state_account_org_idx ON public.provider_sync_state USING btree (account_id, org_id);
CREATE UNIQUE INDEX provider_sync_state_account_sync_scope_key ON public.provider_sync_state USING btree (account_id, sync_scope);
CREATE INDEX provider_sync_state_org_idx ON public.provider_sync_state USING btree (org_id, status);
CREATE UNIQUE INDEX provider_sync_state_pkey ON public.provider_sync_state USING btree (id);
```

Triggers:

```sql
CREATE TRIGGER provider_sync_state_set_updated_at BEFORE UPDATE ON public.provider_sync_state FOR EACH ROW EXECUTE FUNCTION set_updated_at();
```

## saved_views

RLS enabled: **false**.

Actual non-test source references: [internal/identity/authorization.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/identity/authorization.go), [internal/savedviews/repository.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/savedviews/repository.go)

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `uuid / uuid` | NO | `gen_random_uuid()` |
| `org_id` | `uuid / uuid` | NO | `—` |
| `scope` | `text / text` | NO | `—` |
| `name` | `text / text` | NO | `—` |
| `visibility` | `text / text` | NO | `—` |
| `owner_user_id` | `uuid / uuid` | YES | `—` |
| `created_by` | `uuid / uuid` | YES | `—` |
| `filters` | `jsonb / jsonb` | NO | `—` |
| `created_at` | `timestamp with time zone / timestamptz` | NO | `now()` |
| `updated_at` | `timestamp with time zone / timestamptz` | NO | `now()` |

Constraints:

```sql
CHECK ((jsonb_typeof(filters) = 'object'::text));
CHECK (((char_length(TRIM(BOTH FROM name)) >= 1) AND (char_length(TRIM(BOTH FROM name)) <= 100)));
CHECK ((scope = ANY (ARRAY['inbox'::text, 'pipeline'::text, 'contacts'::text])));
CHECK ((visibility = ANY (ARRAY['personal'::text, 'shared'::text])));
CHECK ((((visibility = 'personal'::text) AND (owner_user_id IS NOT NULL)) OR ((visibility = 'shared'::text) AND (owner_user_id IS NULL))));
FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE SET NULL;
FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
FOREIGN KEY (owner_user_id) REFERENCES users(id) ON DELETE CASCADE;
PRIMARY KEY (id);
```

Indexes:

```sql
CREATE UNIQUE INDEX saved_views_personal_name_idx ON public.saved_views USING btree (org_id, scope, owner_user_id, lower(name)) WHERE (visibility = 'personal'::text);
CREATE UNIQUE INDEX saved_views_pkey ON public.saved_views USING btree (id);
CREATE INDEX saved_views_scope_idx ON public.saved_views USING btree (org_id, scope, visibility, name);
CREATE UNIQUE INDEX saved_views_shared_name_idx ON public.saved_views USING btree (org_id, scope, lower(name)) WHERE (visibility = 'shared'::text);
```

Triggers:

```sql
CREATE TRIGGER saved_views_set_updated_at BEFORE UPDATE ON public.saved_views FOR EACH ROW EXECUTE FUNCTION set_updated_at();
```

## schema_migrations

RLS enabled: **false**.

Actual non-test source references: [internal/platform/migrate/migrate.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/platform/migrate/migrate.go)

| Column | Type | Nullable | Default |
|---|---|---|---|
| `version` | `integer / int4` | NO | `—` |
| `name` | `text / text` | NO | `—` |
| `checksum` | `text / text` | NO | `—` |
| `applied_at` | `timestamp with time zone / timestamptz` | NO | `now()` |
| `duration_ms` | `integer / int4` | NO | `—` |

Constraints:

```sql
PRIMARY KEY (version);
```

Indexes:

```sql
CREATE UNIQUE INDEX schema_migrations_pkey ON public.schema_migrations USING btree (version);
```

## transactional_email_events

RLS enabled: **false**.

Actual non-test source references: [internal/transactionalemail/sns_webhook.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/transactionalemail/sns_webhook.go)

| Column | Type | Nullable | Default |
|---|---|---|---|
| `sns_message_id` | `text / text` | NO | `—` |
| `event_type` | `text / text` | NO | `—` |
| `received_at` | `timestamp with time zone / timestamptz` | NO | `now()` |

Constraints:

```sql
CHECK ((event_type = ANY (ARRAY['bounce'::text, 'complaint'::text])));
PRIMARY KEY (sns_message_id);
```

Indexes:

```sql
CREATE UNIQUE INDEX transactional_email_events_pkey ON public.transactional_email_events USING btree (sns_message_id);
```

## transactional_email_outbox

RLS enabled: **false**.

Actual non-test source references: [internal/transactionalemail/email.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/transactionalemail/email.go)

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `uuid / uuid` | NO | `—` |
| `idempotency_key` | `text / text` | NO | `—` |
| `recipient` | `text / text` | NO | `—` |
| `template` | `text / text` | NO | `—` |
| `payload_ciphertext` | `text / text` | NO | `—` |
| `payload_hash` | `bytea / bytea` | NO | `—` |
| `status` | `text / text` | NO | `'pending'::text` |
| `attempts` | `integer / int4` | NO | `0` |
| `next_attempt_at` | `timestamp with time zone / timestamptz` | NO | `now()` |
| `lease_until` | `timestamp with time zone / timestamptz` | YES | `—` |
| `lease_token` | `uuid / uuid` | YES | `—` |
| `provider_message_id` | `text / text` | YES | `—` |
| `last_error` | `text / text` | YES | `—` |
| `created_at` | `timestamp with time zone / timestamptz` | NO | `now()` |
| `updated_at` | `timestamp with time zone / timestamptz` | NO | `now()` |
| `sent_at` | `timestamp with time zone / timestamptz` | YES | `—` |

Constraints:

```sql
CHECK (((status = 'processing'::text) = ((lease_until IS NOT NULL) AND (lease_token IS NOT NULL))));
CHECK ((attempts >= 0));
CHECK ((status = ANY (ARRAY['pending'::text, 'processing'::text, 'sent'::text, 'dead'::text])));
CHECK (((status = 'sent'::text) = (sent_at IS NOT NULL)));
PRIMARY KEY (id);
UNIQUE (idempotency_key);
```

Indexes:

```sql
CREATE INDEX transactional_email_outbox_due_idx ON public.transactional_email_outbox USING btree (next_attempt_at, created_at) WHERE (status = ANY (ARRAY['pending'::text, 'processing'::text]));
CREATE INDEX transactional_email_outbox_expired_lease_idx ON public.transactional_email_outbox USING btree (lease_until) WHERE (status = 'processing'::text);
CREATE UNIQUE INDEX transactional_email_outbox_idempotency_key_key ON public.transactional_email_outbox USING btree (idempotency_key);
CREATE UNIQUE INDEX transactional_email_outbox_pkey ON public.transactional_email_outbox USING btree (id);
```

## transactional_email_suppressions

RLS enabled: **false**.

Actual non-test source references: [internal/transactionalemail/sns_webhook.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/transactionalemail/sns_webhook.go), [internal/transactionalemail/email.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/transactionalemail/email.go)

| Column | Type | Nullable | Default |
|---|---|---|---|
| `recipient` | `text / text` | NO | `—` |
| `reason` | `text / text` | NO | `—` |
| `sns_message_id` | `text / text` | NO | `—` |
| `created_at` | `timestamp with time zone / timestamptz` | NO | `now()` |

Constraints:

```sql
CHECK ((reason = ANY (ARRAY['bounce'::text, 'complaint'::text])));
FOREIGN KEY (sns_message_id) REFERENCES transactional_email_events(sns_message_id);
PRIMARY KEY (recipient);
```

Indexes:

```sql
CREATE UNIQUE INDEX transactional_email_suppressions_pkey ON public.transactional_email_suppressions USING btree (recipient);
```

## users

RLS enabled: **false**.

Actual non-test source references: [internal/inbox/escalation.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/escalation.go), [internal/inbox/notifications.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/inbox/notifications.go), [internal/identity/domain.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/identity/domain.go), [internal/identity/supabase.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/identity/supabase.go), [internal/identity/repository.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/identity/repository.go), [internal/leads/postgres_repository.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/leads/postgres_repository.go), [internal/workflows/management_repository.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/workflows/management_repository.go), [internal/workflows/runtime.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/workflows/runtime.go), [internal/httpapi/escalation.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/escalation.go), [internal/httpapi/workflow_generation.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/workflow_generation.go), [internal/httpapi/escalations_queue.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/escalations_queue.go), [internal/httpapi/conversations.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/conversations.go), [internal/httpapi/manual_escalation.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/manual_escalation.go)

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `uuid / uuid` | NO | `gen_random_uuid()` |
| `email` | `USER-DEFINED / citext` | NO | `—` |
| `display_name` | `text / text` | NO | `''::text` |
| `auth_subject` | `text / text` | YES | `—` |
| `status` | `text / text` | NO | `'active'::text` |
| `created_at` | `timestamp with time zone / timestamptz` | NO | `now()` |
| `updated_at` | `timestamp with time zone / timestamptz` | NO | `now()` |

Constraints:

```sql
CHECK ((status = ANY (ARRAY['active'::text, 'disabled'::text])));
PRIMARY KEY (id);
UNIQUE (auth_subject);
UNIQUE (email);
```

Indexes:

```sql
CREATE UNIQUE INDEX users_auth_subject_key ON public.users USING btree (auth_subject);
CREATE UNIQUE INDEX users_email_key ON public.users USING btree (email);
CREATE UNIQUE INDEX users_pkey ON public.users USING btree (id);
```

Triggers:

```sql
CREATE TRIGGER users_set_updated_at BEFORE UPDATE ON public.users FOR EACH ROW EXECUTE FUNCTION set_updated_at();
```

## workflow_runs

RLS enabled: **false**.

Actual non-test source references: [internal/workflows/management_repository.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/workflows/management_repository.go), [internal/workflows/runtime.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/workflows/runtime.go), [internal/workflows/retry.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/workflows/retry.go), [internal/httpapi/health.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/health.go)

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `uuid / uuid` | NO | `gen_random_uuid()` |
| `org_id` | `uuid / uuid` | NO | `—` |
| `workflow_id` | `uuid / uuid` | NO | `—` |
| `workflow_version_id` | `uuid / uuid` | NO | `—` |
| `source_message_id` | `uuid / uuid` | YES | `—` |
| `conversation_id` | `uuid / uuid` | YES | `—` |
| `mode` | `text / text` | NO | `—` |
| `status` | `text / text` | NO | `—` |
| `definition_snapshot` | `jsonb / jsonb` | NO | `—` |
| `input_snapshot` | `jsonb / jsonb` | NO | `—` |
| `trace` | `jsonb / jsonb` | NO | `'{}'::jsonb` |
| `error_detail` | `text / text` | YES | `—` |
| `started_at` | `timestamp with time zone / timestamptz` | NO | `now()` |
| `finished_at` | `timestamp with time zone / timestamptz` | NO | `now()` |
| `retry_of_run_id` | `uuid / uuid` | YES | `—` |
| `retried_by_user_id` | `uuid / uuid` | YES | `—` |

Constraints:

```sql
CHECK ((jsonb_typeof(definition_snapshot) = 'object'::text));
CHECK ((jsonb_typeof(input_snapshot) = 'object'::text));
CHECK ((mode = ANY (ARRAY['test'::text, 'live'::text, 'retry'::text])));
CHECK ((((mode = 'retry'::text) AND (retry_of_run_id IS NOT NULL)) OR ((mode <> 'retry'::text) AND (retry_of_run_id IS NULL))));
CHECK ((status = ANY (ARRAY['skipped'::text, 'completed'::text, 'failed'::text, 'running'::text])));
CHECK ((jsonb_typeof(trace) = 'object'::text));
FOREIGN KEY (conversation_id, org_id) REFERENCES conversations(id, org_id) ON DELETE SET NULL (conversation_id);
FOREIGN KEY (source_message_id, org_id) REFERENCES messages(id, org_id) ON DELETE CASCADE;
FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
FOREIGN KEY (retried_by_user_id) REFERENCES users(id) ON DELETE SET NULL;
FOREIGN KEY (retry_of_run_id, org_id) REFERENCES workflow_runs(id, org_id) ON DELETE CASCADE;
FOREIGN KEY (workflow_version_id, org_id) REFERENCES workflow_versions(id, org_id) ON DELETE CASCADE;
FOREIGN KEY (workflow_id, org_id) REFERENCES workflows(id, org_id) ON DELETE CASCADE;
PRIMARY KEY (id);
UNIQUE (id, org_id);
```

Indexes:

```sql
CREATE INDEX workflow_runs_history_idx ON public.workflow_runs USING btree (org_id, workflow_id, started_at DESC);
CREATE UNIQUE INDEX workflow_runs_id_org_key ON public.workflow_runs USING btree (id, org_id);
CREATE UNIQUE INDEX workflow_runs_message_once_idx ON public.workflow_runs USING btree (org_id, workflow_id, source_message_id) WHERE ((source_message_id IS NOT NULL) AND (mode = 'live'::text));
CREATE UNIQUE INDEX workflow_runs_pkey ON public.workflow_runs USING btree (id);
CREATE UNIQUE INDEX workflow_runs_retry_parent_once_idx ON public.workflow_runs USING btree (retry_of_run_id) WHERE (retry_of_run_id IS NOT NULL);
```

## workflow_versions

RLS enabled: **false**.

Actual non-test source references: [internal/workflows/management_repository.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/workflows/management_repository.go), [internal/workflows/runtime.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/workflows/runtime.go)

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `uuid / uuid` | NO | `gen_random_uuid()` |
| `org_id` | `uuid / uuid` | NO | `—` |
| `workflow_id` | `uuid / uuid` | NO | `—` |
| `version` | `integer / int4` | NO | `—` |
| `definition_schema` | `text / text` | NO | `'inbound.v1'::text` |
| `definition` | `jsonb / jsonb` | NO | `—` |
| `checksum` | `text / text` | NO | `—` |
| `status` | `text / text` | NO | `'draft'::text` |
| `created_by` | `uuid / uuid` | YES | `—` |
| `published_by` | `uuid / uuid` | YES | `—` |
| `published_at` | `timestamp with time zone / timestamptz` | YES | `—` |
| `created_at` | `timestamp with time zone / timestamptz` | NO | `now()` |
| `updated_at` | `timestamp with time zone / timestamptz` | NO | `now()` |

Constraints:

```sql
CHECK ((checksum ~ '^[a-f0-9]{64}$'::text));
CHECK ((jsonb_typeof(definition) = 'object'::text));
CHECK ((definition_schema = 'inbound.v1'::text));
CHECK (((status = ANY (ARRAY['published'::text, 'retired'::text])) = ((published_by IS NOT NULL) AND (published_at IS NOT NULL))));
CHECK ((status = ANY (ARRAY['draft'::text, 'published'::text, 'retired'::text])));
CHECK ((version > 0));
FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE SET NULL;
FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
FOREIGN KEY (published_by) REFERENCES users(id) ON DELETE SET NULL;
FOREIGN KEY (workflow_id, org_id) REFERENCES workflows(id, org_id) ON DELETE CASCADE;
PRIMARY KEY (id);
UNIQUE (id, org_id);
UNIQUE (workflow_id, version);
```

Indexes:

```sql
CREATE UNIQUE INDEX workflow_versions_id_org_key ON public.workflow_versions USING btree (id, org_id);
CREATE UNIQUE INDEX workflow_versions_pkey ON public.workflow_versions USING btree (id);
CREATE UNIQUE INDEX workflow_versions_sequence_key ON public.workflow_versions USING btree (workflow_id, version);
CREATE INDEX workflow_versions_workflow_idx ON public.workflow_versions USING btree (org_id, workflow_id, version DESC);
```

Triggers:

```sql
CREATE TRIGGER workflow_versions_immutable BEFORE DELETE OR UPDATE ON public.workflow_versions FOR EACH ROW EXECUTE FUNCTION workflow_versions_protect_published();
CREATE TRIGGER workflow_versions_set_updated_at BEFORE UPDATE ON public.workflow_versions FOR EACH ROW EXECUTE FUNCTION set_updated_at();
```

## workflows

RLS enabled: **false**.

Actual non-test source references: [internal/workflowbuilder/builder.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/workflowbuilder/builder.go), [internal/workflows/management_repository.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/workflows/management_repository.go), [internal/workflows/runtime.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/workflows/runtime.go), [internal/workflows/definition.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/workflows/definition.go), [internal/workflows/retry.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/workflows/retry.go), [internal/httpapi/server.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/server.go), [internal/httpapi/health.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/health.go), [internal/httpapi/workflows.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/workflows.go), [internal/httpapi/routes.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/httpapi/routes.go), [workers/worker/main.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/workers/worker/main.go)

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `uuid / uuid` | NO | `gen_random_uuid()` |
| `org_id` | `uuid / uuid` | NO | `—` |
| `name` | `text / text` | NO | `—` |
| `description` | `text / text` | NO | `''::text` |
| `status` | `text / text` | NO | `'draft'::text` |
| `current_version_id` | `uuid / uuid` | YES | `—` |
| `created_by` | `uuid / uuid` | YES | `—` |
| `created_at` | `timestamp with time zone / timestamptz` | NO | `now()` |
| `updated_at` | `timestamp with time zone / timestamptz` | NO | `now()` |
| `active_since` | `timestamp with time zone / timestamptz` | YES | `—` |

Constraints:

```sql
CHECK (((status <> ALL (ARRAY['active'::text, 'paused'::text])) OR (current_version_id IS NOT NULL)));
CHECK ((char_length(description) <= 2000));
CHECK (((char_length(TRIM(BOTH FROM name)) >= 1) AND (char_length(TRIM(BOTH FROM name)) <= 140)));
CHECK ((status = ANY (ARRAY['draft'::text, 'active'::text, 'paused'::text, 'archived'::text])));
FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE SET NULL;
FOREIGN KEY (current_version_id, org_id) REFERENCES workflow_versions(id, org_id) ON DELETE SET NULL (current_version_id);
FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
PRIMARY KEY (id);
UNIQUE (id, org_id);
UNIQUE (org_id, name);
```

Indexes:

```sql
CREATE UNIQUE INDEX workflows_id_org_key ON public.workflows USING btree (id, org_id);
CREATE UNIQUE INDEX workflows_name_org_key ON public.workflows USING btree (org_id, name);
CREATE UNIQUE INDEX workflows_pkey ON public.workflows USING btree (id);
```

Triggers:

```sql
CREATE TRIGGER workflows_set_updated_at BEFORE UPDATE ON public.workflows FOR EACH ROW EXECUTE FUNCTION set_updated_at();
```

## workspace_invitations

RLS enabled: **false**.

Actual non-test source references: [internal/identity/invitelinks_repository.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/identity/invitelinks_repository.go), [internal/identity/invitelinks.go](/Users/shriyansgandhi/Documents/Code/InquiryAIAgent/internal/identity/invitelinks.go)

| Column | Type | Nullable | Default |
|---|---|---|---|
| `id` | `uuid / uuid` | NO | `—` |
| `org_id` | `uuid / uuid` | NO | `—` |
| `role` | `text / text` | NO | `—` |
| `note` | `text / text` | NO | `''::text` |
| `token_hash` | `text / text` | NO | `—` |
| `created_by` | `uuid / uuid` | NO | `—` |
| `created_at` | `timestamp with time zone / timestamptz` | NO | `now()` |
| `expires_at` | `timestamp with time zone / timestamptz` | NO | `—` |
| `accepted_by` | `uuid / uuid` | YES | `—` |
| `accepted_at` | `timestamp with time zone / timestamptz` | YES | `—` |
| `revoked_at` | `timestamp with time zone / timestamptz` | YES | `—` |

Constraints:

```sql
CHECK (((accepted_by IS NULL) = (accepted_at IS NULL)));
CHECK ((expires_at > created_at));
CHECK ((char_length(note) <= 200));
CHECK ((role = ANY (ARRAY['owner'::text, 'admin'::text, 'agent'::text])));
CHECK (((accepted_at IS NULL) OR (revoked_at IS NULL)));
CHECK ((token_hash ~ '^[0-9a-f]{64}$'::text));
FOREIGN KEY (accepted_by) REFERENCES users(id);
FOREIGN KEY (created_by) REFERENCES users(id);
FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
PRIMARY KEY (id);
UNIQUE (token_hash);
```

Indexes:

```sql
CREATE INDEX workspace_invitations_open_idx ON public.workspace_invitations USING btree (org_id, created_at DESC) WHERE ((accepted_at IS NULL) AND (revoked_at IS NULL));
CREATE UNIQUE INDEX workspace_invitations_pkey ON public.workspace_invitations USING btree (id);
CREATE UNIQUE INDEX workspace_invitations_token_hash_key ON public.workspace_invitations USING btree (token_hash);
```

## Application functions

### audit_events_is_append_only

```sql
CREATE OR REPLACE FUNCTION public.audit_events_is_append_only()
 RETURNS trigger
 LANGUAGE plpgsql
AS $function$
BEGIN
    RAISE EXCEPTION 'audit_events is append-only; % is not permitted', TG_OP
        USING ERRCODE = 'insufficient_privilege';
END;
$function$

```

### knowledge_items_build_search_vector

```sql
CREATE OR REPLACE FUNCTION public.knowledge_items_build_search_vector()
 RETURNS trigger
 LANGUAGE plpgsql
AS $function$
BEGIN
    NEW.search_tsv :=
        setweight(to_tsvector('simple',coalesce(NEW.title,'')),'A') ||
        setweight(to_tsvector('simple',coalesce(NEW.body,'')),'B') ||
        setweight(to_tsvector('simple',array_to_string(coalesce(NEW.tags,ARRAY[]::text[]),' ')),'C');
    RETURN NEW;
END;
$function$

```

### set_updated_at

```sql
CREATE OR REPLACE FUNCTION public.set_updated_at()
 RETURNS trigger
 LANGUAGE plpgsql
AS $function$
BEGIN
    NEW.updated_at = now();
    RETURN NEW;
END;
$function$

```

### workflow_versions_protect_published

```sql
CREATE OR REPLACE FUNCTION public.workflow_versions_protect_published()
 RETURNS trigger
 LANGUAGE plpgsql
AS $function$
BEGIN
    IF TG_OP='DELETE' THEN
        IF OLD.status IN ('published','retired') THEN
            RAISE EXCEPTION 'published workflow version % cannot be deleted',OLD.id
                USING ERRCODE='check_violation';
        END IF;
        RETURN OLD;
    END IF;
    IF OLD.status IN ('published','retired') THEN
        IF OLD.status='retired' OR NEW.status NOT IN ('published','retired') OR NEW.definition IS DISTINCT FROM OLD.definition OR NEW.checksum IS DISTINCT FROM OLD.checksum OR NEW.version IS DISTINCT FROM OLD.version OR NEW.workflow_id IS DISTINCT FROM OLD.workflow_id OR NEW.published_by IS DISTINCT FROM OLD.published_by OR NEW.published_at IS DISTINCT FROM OLD.published_at THEN
            RAISE EXCEPTION 'published workflow version % is immutable',OLD.id
                USING ERRCODE='check_violation';
        END IF;
    END IF;
    RETURN NEW;
END;
$function$

```

## Privilege statements from baseline migration

These are source statements, not a verification of hosted role grants. Their broad scope is a deployment concern (audit F12).

```sql
REVOKE ALL PRIVILEGES ON ALL TABLES IN SCHEMA public FROM PUBLIC;
REVOKE ALL PRIVILEGES ON ALL SEQUENCES IN SCHEMA public FROM PUBLIC;
REVOKE ALL PRIVILEGES ON ALL FUNCTIONS IN SCHEMA public FROM PUBLIC;
            EXECUTE format('REVOKE ALL PRIVILEGES ON ALL TABLES IN SCHEMA public FROM %I', role_name);
            EXECUTE format('REVOKE ALL PRIVILEGES ON ALL SEQUENCES IN SCHEMA public FROM %I', role_name);
            EXECUTE format('REVOKE ALL PRIVILEGES ON ALL FUNCTIONS IN SCHEMA public FROM %I', role_name);
            EXECUTE format('ALTER DEFAULT PRIVILEGES IN SCHEMA public REVOKE ALL ON TABLES FROM %I', role_name);
            EXECUTE format('ALTER DEFAULT PRIVILEGES IN SCHEMA public REVOKE ALL ON SEQUENCES FROM %I', role_name);
            EXECUTE format('ALTER DEFAULT PRIVILEGES IN SCHEMA public REVOKE ALL ON FUNCTIONS FROM %I', role_name);
ALTER DEFAULT PRIVILEGES IN SCHEMA public REVOKE ALL ON TABLES FROM PUBLIC;
ALTER DEFAULT PRIVILEGES IN SCHEMA public REVOKE ALL ON SEQUENCES FROM PUBLIC;
ALTER DEFAULT PRIVILEGES IN SCHEMA public REVOKE ALL ON FUNCTIONS FROM PUBLIC;
```
