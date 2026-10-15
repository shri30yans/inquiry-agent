-- Primary/unique/foreign-key constraints, query indexes, and triggers.
-- Tenant integrity is enforced in PostgreSQL as well as the Go API.
COMMENT ON COLUMN public.users.auth_subject IS 'Verified Supabase subject. NULL is allowed for legacy profiles until their owners re-register with a confirmed email.';

ALTER TABLE ONLY public.assistant_draft_attempts
    ADD CONSTRAINT assistant_draft_attempts_pkey PRIMARY KEY (source_message_id);


--
-- Name: assistant_channel_policies assistant_channel_policies_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.assistant_channel_policies
    ADD CONSTRAINT assistant_channel_policies_pkey PRIMARY KEY (org_id, channel);


--
-- Name: audit_events audit_events_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.audit_events
    ADD CONSTRAINT audit_events_pkey PRIMARY KEY (id);


--
-- Name: background_jobs background_jobs_idempotency_key_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.background_jobs
    ADD CONSTRAINT background_jobs_idempotency_key_key UNIQUE (idempotency_key);


--
-- Name: background_jobs background_jobs_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.background_jobs
    ADD CONSTRAINT background_jobs_pkey PRIMARY KEY (id);


--
-- Name: channel_accounts channel_accounts_id_org_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.channel_accounts
    ADD CONSTRAINT channel_accounts_id_org_key UNIQUE (id, org_id);


--
-- Name: channel_accounts channel_accounts_org_address_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.channel_accounts
    ADD CONSTRAINT channel_accounts_org_address_key UNIQUE (org_id, channel, from_address);


--
-- Name: channel_accounts channel_accounts_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.channel_accounts
    ADD CONSTRAINT channel_accounts_pkey PRIMARY KEY (id);


--
-- Name: channel_credentials channel_credentials_account_credential_key_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.channel_credentials
    ADD CONSTRAINT channel_credentials_account_credential_key_key UNIQUE (account_id, credential_key);


--
-- Name: channel_credentials channel_credentials_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.channel_credentials
    ADD CONSTRAINT channel_credentials_pkey PRIMARY KEY (id);


--
-- Name: conversation_assignment_events conversation_assignment_events_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.conversation_assignment_events
    ADD CONSTRAINT conversation_assignment_events_pkey PRIMARY KEY (id);


--
-- Name: conversation_escalations conversation_escalations_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.conversation_escalations
    ADD CONSTRAINT conversation_escalations_pkey PRIMARY KEY (id);


--
-- Name: conversations conversations_id_org_account_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.conversations
    ADD CONSTRAINT conversations_id_org_account_key UNIQUE (id, org_id, account_id);


--
-- Name: conversations conversations_id_org_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.conversations
    ADD CONSTRAINT conversations_id_org_key UNIQUE (id, org_id);


--
-- Name: conversations conversations_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.conversations
    ADD CONSTRAINT conversations_pkey PRIMARY KEY (id);


--
-- Name: conversations conversations_provider_thread_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.conversations
    ADD CONSTRAINT conversations_provider_thread_key UNIQUE (account_id, provider_thread_id);


--
-- Name: customer_identities customer_identities_org_kind_value_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.customer_identities
    ADD CONSTRAINT customer_identities_org_kind_value_key UNIQUE (org_id, kind, value);


--
-- Name: customer_identities customer_identities_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.customer_identities
    ADD CONSTRAINT customer_identities_pkey PRIMARY KEY (id);


--
-- Name: customers customers_id_org_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.customers
    ADD CONSTRAINT customers_id_org_key UNIQUE (id, org_id);


--
-- Name: customers customers_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.customers
    ADD CONSTRAINT customers_pkey PRIMARY KEY (id);


--
-- Name: delivery_reconciliation_events delivery_reconciliation_events_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.delivery_reconciliation_events
    ADD CONSTRAINT delivery_reconciliation_events_pkey PRIMARY KEY (id);


--
-- Name: drafts drafts_auto_request_id_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.drafts
    ADD CONSTRAINT drafts_auto_request_id_key UNIQUE (auto_request_id);


--
-- Name: drafts drafts_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.drafts
    ADD CONSTRAINT drafts_pkey PRIMARY KEY (id);


--
-- Name: email_reply_templates email_reply_templates_org_label_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.email_reply_templates
    ADD CONSTRAINT email_reply_templates_org_label_key UNIQUE (org_id, label);


--
-- Name: email_reply_templates email_reply_templates_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.email_reply_templates
    ADD CONSTRAINT email_reply_templates_pkey PRIMARY KEY (id);


--
-- Name: escalation_rules escalation_rules_org_name_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.escalation_rules
    ADD CONSTRAINT escalation_rules_org_name_key UNIQUE (org_id, name);


--
-- Name: escalation_rules escalation_rules_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.escalation_rules
    ADD CONSTRAINT escalation_rules_pkey PRIMARY KEY (id);


--
-- Name: knowledge_events knowledge_events_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.knowledge_events
    ADD CONSTRAINT knowledge_events_pkey PRIMARY KEY (id);


--
-- Name: knowledge_items knowledge_id_org_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.knowledge_items
    ADD CONSTRAINT knowledge_id_org_key UNIQUE (id, org_id);


--
-- Name: knowledge_items knowledge_items_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.knowledge_items
    ADD CONSTRAINT knowledge_items_pkey PRIMARY KEY (id);


--
-- Name: knowledge_items knowledge_version_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.knowledge_items
    ADD CONSTRAINT knowledge_version_key UNIQUE (org_id, series_id, version);


--
-- Name: lead_events lead_events_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.lead_events
    ADD CONSTRAINT lead_events_pkey PRIMARY KEY (id);


--
-- Name: leads leads_id_org_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.leads
    ADD CONSTRAINT leads_id_org_key UNIQUE (id, org_id);


--
-- Name: leads leads_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.leads
    ADD CONSTRAINT leads_pkey PRIMARY KEY (id);


--
-- Name: message_attachments message_attachments_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.message_attachments
    ADD CONSTRAINT message_attachments_pkey PRIMARY KEY (id);


--
-- Name: message_attachments message_attachments_storage_key_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.message_attachments
    ADD CONSTRAINT message_attachments_storage_key_key UNIQUE (storage_key);


--
-- Name: message_templates message_templates_org_account_name_language_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.message_templates
    ADD CONSTRAINT message_templates_org_account_name_language_key UNIQUE (org_id, account_id, provider_template_name, language);


--
-- Name: message_templates message_templates_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.message_templates
    ADD CONSTRAINT message_templates_pkey PRIMARY KEY (id);


--
-- Name: messages messages_id_org_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.messages
    ADD CONSTRAINT messages_id_org_key UNIQUE (id, org_id);


--
-- Name: messages messages_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.messages
    ADD CONSTRAINT messages_pkey PRIMARY KEY (id);


--
-- Name: messages messages_provider_id_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.messages
    ADD CONSTRAINT messages_provider_id_key UNIQUE (account_id, provider_message_id);


--
-- Name: notifications notifications_org_user_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.notifications
    ADD CONSTRAINT notifications_org_user_key UNIQUE (org_id, user_id, notification_key);


--
-- Name: notifications notifications_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.notifications
    ADD CONSTRAINT notifications_pkey PRIMARY KEY (id);


--
-- Name: organization_memberships organization_memberships_org_user_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.organization_memberships
    ADD CONSTRAINT organization_memberships_org_user_key UNIQUE (org_id, user_id);


--
-- Name: organization_memberships organization_memberships_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.organization_memberships
    ADD CONSTRAINT organization_memberships_pkey PRIMARY KEY (id);


--
-- Name: organizations organizations_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.organizations
    ADD CONSTRAINT organizations_pkey PRIMARY KEY (id);


--
-- Name: organizations organizations_slug_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.organizations
    ADD CONSTRAINT organizations_slug_key UNIQUE (slug);


--
-- Name: provider_events provider_events_org_provider_delivery_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.provider_events
    ADD CONSTRAINT provider_events_org_provider_delivery_key UNIQUE (org_id, provider, delivery_id);


--
-- Name: provider_events provider_events_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.provider_events
    ADD CONSTRAINT provider_events_pkey PRIMARY KEY (id);


--
-- Name: provider_sync_state provider_sync_state_account_sync_scope_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.provider_sync_state
    ADD CONSTRAINT provider_sync_state_account_sync_scope_key UNIQUE (account_id, sync_scope);


--
-- Name: provider_sync_state provider_sync_state_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.provider_sync_state
    ADD CONSTRAINT provider_sync_state_pkey PRIMARY KEY (id);


--
-- Name: saved_views saved_views_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.saved_views
    ADD CONSTRAINT saved_views_pkey PRIMARY KEY (id);


--
-- Name: transactional_email_events transactional_email_events_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.transactional_email_events
    ADD CONSTRAINT transactional_email_events_pkey PRIMARY KEY (sns_message_id);


--
-- Name: transactional_email_outbox transactional_email_outbox_idempotency_key_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.transactional_email_outbox
    ADD CONSTRAINT transactional_email_outbox_idempotency_key_key UNIQUE (idempotency_key);


--
-- Name: transactional_email_outbox transactional_email_outbox_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.transactional_email_outbox
    ADD CONSTRAINT transactional_email_outbox_pkey PRIMARY KEY (id);


--
-- Name: transactional_email_suppressions transactional_email_suppressions_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.transactional_email_suppressions
    ADD CONSTRAINT transactional_email_suppressions_pkey PRIMARY KEY (recipient);


--
-- Name: users users_auth_subject_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.users
    ADD CONSTRAINT users_auth_subject_key UNIQUE (auth_subject);


--
-- Name: users users_email_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.users
    ADD CONSTRAINT users_email_key UNIQUE (email);


--
-- Name: users users_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.users
    ADD CONSTRAINT users_pkey PRIMARY KEY (id);


--
-- Name: workflow_runs workflow_runs_id_org_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workflow_runs
    ADD CONSTRAINT workflow_runs_id_org_key UNIQUE (id, org_id);


--
-- Name: workflow_runs workflow_runs_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workflow_runs
    ADD CONSTRAINT workflow_runs_pkey PRIMARY KEY (id);


--
-- Name: workflow_versions workflow_versions_id_org_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workflow_versions
    ADD CONSTRAINT workflow_versions_id_org_key UNIQUE (id, org_id);


--
-- Name: workflow_versions workflow_versions_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workflow_versions
    ADD CONSTRAINT workflow_versions_pkey PRIMARY KEY (id);


--
-- Name: workflow_versions workflow_versions_sequence_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workflow_versions
    ADD CONSTRAINT workflow_versions_sequence_key UNIQUE (workflow_id, version);


--
-- Name: workflows workflows_id_org_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workflows
    ADD CONSTRAINT workflows_id_org_key UNIQUE (id, org_id);


--
-- Name: workflows workflows_name_org_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workflows
    ADD CONSTRAINT workflows_name_org_key UNIQUE (org_id, name);


--
-- Name: workflows workflows_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workflows
    ADD CONSTRAINT workflows_pkey PRIMARY KEY (id);


--
-- Name: workspace_invitations workspace_invitations_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workspace_invitations
    ADD CONSTRAINT workspace_invitations_pkey PRIMARY KEY (id);


--
-- Name: workspace_invitations workspace_invitations_token_hash_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workspace_invitations
    ADD CONSTRAINT workspace_invitations_token_hash_key UNIQUE (token_hash);


--
-- Name: assistant_draft_attempts_org_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX assistant_draft_attempts_org_idx ON public.assistant_draft_attempts USING btree (org_id);


--
-- Name: audit_events_correlation_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX audit_events_correlation_idx ON public.audit_events USING btree (correlation_id) WHERE (correlation_id IS NOT NULL);


--
-- Name: audit_events_org_time_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX audit_events_org_time_idx ON public.audit_events USING btree (org_id, created_at DESC);


--
-- Name: audit_events_target_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX audit_events_target_idx ON public.audit_events USING btree (org_id, target_type, target_id, created_at DESC);


--
-- Name: background_jobs_completed_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX background_jobs_completed_idx ON public.background_jobs USING btree (completed_at) WHERE (status = 'completed'::text);


--
-- Name: background_jobs_dead_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX background_jobs_dead_idx ON public.background_jobs USING btree (updated_at DESC) WHERE (status = 'dead'::text);


--
-- Name: background_jobs_due_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX background_jobs_due_idx ON public.background_jobs USING btree (available_at, created_at) WHERE (status = ANY (ARRAY['queued'::text, 'retry'::text]));


--
-- Name: background_jobs_expired_lease_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX background_jobs_expired_lease_idx ON public.background_jobs USING btree (lease_until) WHERE (status = 'running'::text);


--
-- Name: channel_accounts_org_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX channel_accounts_org_idx ON public.channel_accounts USING btree (org_id, status);


--
-- Name: channel_accounts_whatsapp_phone_number_id_key; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX channel_accounts_whatsapp_phone_number_id_key ON public.channel_accounts USING btree (((settings ->> 'phone_number_id'::text))) WHERE ((channel = 'whatsapp'::text) AND (provider = 'whatsapp_cloud'::text) AND (settings ? 'phone_number_id'::text));


--
-- Name: channel_credentials_expiry_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX channel_credentials_expiry_idx ON public.channel_credentials USING btree (expires_at) WHERE (expires_at IS NOT NULL);


--
-- Name: conversation_assignment_events_conversation_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX conversation_assignment_events_conversation_idx ON public.conversation_assignment_events USING btree (org_id, conversation_id, created_at DESC);


--
-- Name: conversation_escalations_conversation_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX conversation_escalations_conversation_idx ON public.conversation_escalations USING btree (org_id, conversation_id, created_at DESC);


--
-- Name: conversation_escalations_rule_source_key; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX conversation_escalations_rule_source_key ON public.conversation_escalations USING btree (source_message_id) WHERE (rule_id IS NOT NULL);


--
-- Name: conversation_escalations_sla_due_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX conversation_escalations_sla_due_idx ON public.conversation_escalations USING btree (sla_due_at) WHERE ((sla_due_at IS NOT NULL) AND (sla_notified_at IS NULL));


--
-- Name: conversations_account_org_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX conversations_account_org_idx ON public.conversations USING btree (account_id, org_id);


--
-- Name: conversations_assignee_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX conversations_assignee_idx ON public.conversations USING btree (org_id, assignee_user_id, last_message_at DESC) WHERE (assignee_user_id IS NOT NULL);


--
-- Name: conversations_customer_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX conversations_customer_idx ON public.conversations USING btree (org_id, customer_id) WHERE (customer_id IS NOT NULL);


--
-- Name: conversations_queue_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX conversations_queue_idx ON public.conversations USING btree (org_id, status, last_message_at DESC);


--
-- Name: conversations_snooze_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX conversations_snooze_idx ON public.conversations USING btree (snoozed_until) WHERE (snoozed_until IS NOT NULL);


--
-- Name: customer_identities_customer_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX customer_identities_customer_idx ON public.customer_identities USING btree (customer_id);


--
-- Name: customers_merged_into_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX customers_merged_into_idx ON public.customers USING btree (merged_into) WHERE (merged_into IS NOT NULL);


--
-- Name: customers_merged_into_org_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX customers_merged_into_org_idx ON public.customers USING btree (merged_into, org_id) WHERE (merged_into IS NOT NULL);


--
-- Name: customers_org_name_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX customers_org_name_idx ON public.customers USING btree (org_id, lower(display_name) text_pattern_ops);


--
-- Name: customers_org_status_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX customers_org_status_idx ON public.customers USING btree (org_id, status, updated_at DESC);


--
-- Name: customers_org_tags_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX customers_org_tags_idx ON public.customers USING gin (tags);


--
-- Name: delivery_reconciliation_events_message_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX delivery_reconciliation_events_message_idx ON public.delivery_reconciliation_events USING btree (org_id, message_id, created_at DESC);


--
-- Name: drafts_auto_reply_queue_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX drafts_auto_reply_queue_idx ON public.drafts USING btree (created_at, id) WHERE (auto_reply_state = 'queued'::text);


--
-- Name: drafts_conversation_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX drafts_conversation_idx ON public.drafts USING btree (conversation_id, created_at DESC);


--
-- Name: drafts_queue_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX drafts_queue_idx ON public.drafts USING btree (org_id, status, created_at DESC);


--
-- Name: drafts_reviewer_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX drafts_reviewer_idx ON public.drafts USING btree (reviewed_by) WHERE (reviewed_by IS NOT NULL);


--
-- Name: drafts_sent_message_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX drafts_sent_message_idx ON public.drafts USING btree (sent_message_id) WHERE (sent_message_id IS NOT NULL);


--
-- Name: drafts_source_message_key; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX drafts_source_message_key ON public.drafts USING btree (source_message_id) WHERE (source_message_id IS NOT NULL);


--
-- Name: email_reply_templates_org_label_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX email_reply_templates_org_label_idx ON public.email_reply_templates USING btree (org_id, label);


--
-- Name: escalation_rules_enabled_priority_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX escalation_rules_enabled_priority_idx ON public.escalation_rules USING btree (org_id, priority DESC, created_at) WHERE enabled;


--
-- Name: knowledge_events_item_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX knowledge_events_item_idx ON public.knowledge_events USING btree (org_id, item_id, created_at DESC);


--
-- Name: knowledge_one_child_version_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX knowledge_one_child_version_idx ON public.knowledge_items USING btree (org_id, supersedes_id) WHERE (supersedes_id IS NOT NULL);


--
-- Name: knowledge_one_published_version_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX knowledge_one_published_version_idx ON public.knowledge_items USING btree (org_id, series_id) WHERE (status = 'published'::text);


--
-- Name: knowledge_org_status_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX knowledge_org_status_idx ON public.knowledge_items USING btree (org_id, status, kind, updated_at DESC);


--
-- Name: knowledge_search_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX knowledge_search_idx ON public.knowledge_items USING gin (search_tsv);


--
-- Name: lead_events_lead_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX lead_events_lead_idx ON public.lead_events USING btree (org_id, lead_id, created_at DESC);


--
-- Name: leads_conversation_active_key; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX leads_conversation_active_key ON public.leads USING btree (org_id, conversation_id) WHERE ((conversation_id IS NOT NULL) AND (stage <> ALL (ARRAY['won'::text, 'lost'::text])));


--
-- Name: leads_follow_up_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX leads_follow_up_idx ON public.leads USING btree (org_id, follow_up_at) WHERE ((follow_up_at IS NOT NULL) AND (closed_at IS NULL));


--
-- Name: leads_owner_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX leads_owner_idx ON public.leads USING btree (org_id, owner_user_id, stage) WHERE (owner_user_id IS NOT NULL);


--
-- Name: leads_pipeline_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX leads_pipeline_idx ON public.leads USING btree (org_id, stage, updated_at DESC);


--
-- Name: message_attachments_message_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX message_attachments_message_idx ON public.message_attachments USING btree (org_id, message_id) WHERE (message_id IS NOT NULL);


--
-- Name: message_attachments_staged_expiry_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX message_attachments_staged_expiry_idx ON public.message_attachments USING btree (expires_at) WHERE (status = 'staged'::text);


--
-- Name: message_templates_org_account_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX message_templates_org_account_idx ON public.message_templates USING btree (org_id, account_id, label);


--
-- Name: messages_client_request_key; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX messages_client_request_key ON public.messages USING btree (org_id, client_request_id) WHERE (client_request_id IS NOT NULL);


--
-- Name: messages_conversation_account_org_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX messages_conversation_account_org_idx ON public.messages USING btree (conversation_id, org_id, account_id);


--
-- Name: messages_conversation_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX messages_conversation_idx ON public.messages USING btree (conversation_id, sent_at);


--
-- Name: messages_in_reply_to_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX messages_in_reply_to_idx ON public.messages USING btree (org_id, in_reply_to) WHERE (in_reply_to IS NOT NULL);


--
-- Name: messages_org_time_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX messages_org_time_idx ON public.messages USING btree (org_id, received_at DESC);


--
-- Name: messages_queued_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX messages_queued_idx ON public.messages USING btree (created_at) WHERE ((direction = 'outbound'::text) AND (delivery_status = 'queued'::text));


--
-- Name: messages_reconcile_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX messages_reconcile_idx ON public.messages USING btree (received_at) WHERE reconcile_required;


--
-- Name: messages_thread_lookup_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX messages_thread_lookup_idx ON public.messages USING btree (org_id, internet_message_id) WHERE (internet_message_id IS NOT NULL);


--
-- Name: messages_thread_references_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX messages_thread_references_idx ON public.messages USING gin (thread_references);


--
-- Name: notifications_user_unread_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX notifications_user_unread_idx ON public.notifications USING btree (org_id, user_id, created_at DESC) WHERE (read_at IS NULL);


--
-- Name: organization_memberships_user_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX organization_memberships_user_idx ON public.organization_memberships USING btree (user_id) WHERE (status = 'active'::text);


--
-- Name: provider_events_account_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX provider_events_account_idx ON public.provider_events USING btree (account_id) WHERE (account_id IS NOT NULL);


--
-- Name: provider_events_account_org_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX provider_events_account_org_idx ON public.provider_events USING btree (account_id, org_id) WHERE (account_id IS NOT NULL);


--
-- Name: provider_events_pending_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX provider_events_pending_idx ON public.provider_events USING btree (received_at) WHERE (status = 'received'::text);


--
-- Name: provider_sync_state_account_org_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX provider_sync_state_account_org_idx ON public.provider_sync_state USING btree (account_id, org_id);


--
-- Name: provider_sync_state_org_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX provider_sync_state_org_idx ON public.provider_sync_state USING btree (org_id, status);


--
-- Name: saved_views_personal_name_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX saved_views_personal_name_idx ON public.saved_views USING btree (org_id, scope, owner_user_id, lower(name)) WHERE (visibility = 'personal'::text);


--
-- Name: saved_views_scope_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX saved_views_scope_idx ON public.saved_views USING btree (org_id, scope, visibility, name);


--
-- Name: saved_views_shared_name_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX saved_views_shared_name_idx ON public.saved_views USING btree (org_id, scope, lower(name)) WHERE (visibility = 'shared'::text);


--
-- Name: transactional_email_outbox_due_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX transactional_email_outbox_due_idx ON public.transactional_email_outbox USING btree (next_attempt_at, created_at) WHERE (status = ANY (ARRAY['pending'::text, 'processing'::text]));


--
-- Name: transactional_email_outbox_expired_lease_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX transactional_email_outbox_expired_lease_idx ON public.transactional_email_outbox USING btree (lease_until) WHERE (status = 'processing'::text);


--
-- Name: workflow_runs_history_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX workflow_runs_history_idx ON public.workflow_runs USING btree (org_id, workflow_id, started_at DESC);


--
-- Name: workflow_runs_message_once_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX workflow_runs_message_once_idx ON public.workflow_runs USING btree (org_id, workflow_id, source_message_id) WHERE ((source_message_id IS NOT NULL) AND (mode = 'live'::text));


--
-- Name: workflow_runs_retry_parent_once_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX workflow_runs_retry_parent_once_idx ON public.workflow_runs USING btree (retry_of_run_id) WHERE (retry_of_run_id IS NOT NULL);


--
-- Name: workflow_versions_workflow_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX workflow_versions_workflow_idx ON public.workflow_versions USING btree (org_id, workflow_id, version DESC);


--
-- Name: workspace_invitations_open_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX workspace_invitations_open_idx ON public.workspace_invitations USING btree (org_id, created_at DESC) WHERE ((accepted_at IS NULL) AND (revoked_at IS NULL));


--
-- Name: assistant_channel_policies assistant_channel_policies_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER assistant_channel_policies_set_updated_at BEFORE UPDATE ON public.assistant_channel_policies FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();


--
-- Name: audit_events audit_events_reject_mutation; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER audit_events_reject_mutation BEFORE DELETE OR UPDATE ON public.audit_events FOR EACH ROW EXECUTE FUNCTION public.audit_events_is_append_only();


--
-- Name: channel_accounts channel_accounts_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER channel_accounts_set_updated_at BEFORE UPDATE ON public.channel_accounts FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();


--
-- Name: channel_credentials channel_credentials_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER channel_credentials_set_updated_at BEFORE UPDATE ON public.channel_credentials FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();


--
-- Name: conversations conversations_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER conversations_set_updated_at BEFORE UPDATE ON public.conversations FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();


--
-- Name: customer_identities customer_identities_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER customer_identities_set_updated_at BEFORE UPDATE ON public.customer_identities FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();


--
-- Name: customers customers_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER customers_set_updated_at BEFORE UPDATE ON public.customers FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();


--
-- Name: drafts drafts_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER drafts_set_updated_at BEFORE UPDATE ON public.drafts FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();


--
-- Name: email_reply_templates email_reply_templates_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER email_reply_templates_set_updated_at BEFORE UPDATE ON public.email_reply_templates FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();


--
-- Name: escalation_rules escalation_rules_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER escalation_rules_set_updated_at BEFORE UPDATE ON public.escalation_rules FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();


--
-- Name: knowledge_items knowledge_items_build_search_vector; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER knowledge_items_build_search_vector BEFORE INSERT OR UPDATE OF title, body, tags ON public.knowledge_items FOR EACH ROW EXECUTE FUNCTION public.knowledge_items_build_search_vector();


--
-- Name: knowledge_items knowledge_items_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER knowledge_items_set_updated_at BEFORE UPDATE ON public.knowledge_items FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();


--
-- Name: leads leads_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER leads_set_updated_at BEFORE UPDATE ON public.leads FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();


--
-- Name: message_templates message_templates_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER message_templates_set_updated_at BEFORE UPDATE ON public.message_templates FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();


--
-- Name: messages messages_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER messages_set_updated_at BEFORE UPDATE ON public.messages FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();


--
-- Name: organization_memberships organization_memberships_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER organization_memberships_set_updated_at BEFORE UPDATE ON public.organization_memberships FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();


--
-- Name: organizations organizations_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER organizations_set_updated_at BEFORE UPDATE ON public.organizations FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();


--
-- Name: provider_events provider_events_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER provider_events_set_updated_at BEFORE UPDATE ON public.provider_events FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();


--
-- Name: provider_sync_state provider_sync_state_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER provider_sync_state_set_updated_at BEFORE UPDATE ON public.provider_sync_state FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();


--
-- Name: saved_views saved_views_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER saved_views_set_updated_at BEFORE UPDATE ON public.saved_views FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();


--
-- Name: users users_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER users_set_updated_at BEFORE UPDATE ON public.users FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();


--
-- Name: workflow_versions workflow_versions_immutable; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER workflow_versions_immutable BEFORE DELETE OR UPDATE ON public.workflow_versions FOR EACH ROW EXECUTE FUNCTION public.workflow_versions_protect_published();


--
-- Name: workflow_versions workflow_versions_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER workflow_versions_set_updated_at BEFORE UPDATE ON public.workflow_versions FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();


--
-- Name: workflows workflows_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER workflows_set_updated_at BEFORE UPDATE ON public.workflows FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();


--
-- Name: assistant_draft_attempts assistant_draft_attempts_org_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.assistant_draft_attempts
    ADD CONSTRAINT assistant_draft_attempts_org_id_fkey FOREIGN KEY (org_id) REFERENCES public.organizations(id) ON DELETE CASCADE;


--
-- Name: assistant_draft_attempts assistant_draft_attempts_source_message_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.assistant_draft_attempts
    ADD CONSTRAINT assistant_draft_attempts_source_message_id_fkey FOREIGN KEY (source_message_id) REFERENCES public.messages(id) ON DELETE CASCADE;


--
-- Name: assistant_channel_policies assistant_channel_policies_org_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.assistant_channel_policies
    ADD CONSTRAINT assistant_channel_policies_org_id_fkey FOREIGN KEY (org_id) REFERENCES public.organizations(id) ON DELETE CASCADE;


--
-- Name: assistant_channel_policies assistant_channel_policies_updated_by_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.assistant_channel_policies
    ADD CONSTRAINT assistant_channel_policies_updated_by_fkey FOREIGN KEY (updated_by) REFERENCES public.users(id) ON DELETE SET NULL;


--
-- Name: audit_events audit_events_org_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.audit_events
    ADD CONSTRAINT audit_events_org_id_fkey FOREIGN KEY (org_id) REFERENCES public.organizations(id) ON DELETE CASCADE;


--
-- Name: channel_accounts channel_accounts_org_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.channel_accounts
    ADD CONSTRAINT channel_accounts_org_id_fkey FOREIGN KEY (org_id) REFERENCES public.organizations(id) ON DELETE CASCADE;


--
-- Name: channel_credentials channel_credentials_account_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.channel_credentials
    ADD CONSTRAINT channel_credentials_account_id_fkey FOREIGN KEY (account_id) REFERENCES public.channel_accounts(id) ON DELETE CASCADE;


--
-- Name: conversation_assignment_events conversation_assignment_events_actor_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.conversation_assignment_events
    ADD CONSTRAINT conversation_assignment_events_actor_user_id_fkey FOREIGN KEY (actor_user_id) REFERENCES public.users(id) ON DELETE SET NULL;


--
-- Name: conversation_assignment_events conversation_assignment_events_assigned_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.conversation_assignment_events
    ADD CONSTRAINT conversation_assignment_events_assigned_user_id_fkey FOREIGN KEY (assigned_user_id) REFERENCES public.users(id) ON DELETE SET NULL;


--
-- Name: conversation_assignment_events conversation_assignment_events_conversation_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.conversation_assignment_events
    ADD CONSTRAINT conversation_assignment_events_conversation_id_fkey FOREIGN KEY (conversation_id) REFERENCES public.conversations(id) ON DELETE CASCADE;


--
-- Name: conversation_assignment_events conversation_assignment_events_org_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.conversation_assignment_events
    ADD CONSTRAINT conversation_assignment_events_org_id_fkey FOREIGN KEY (org_id) REFERENCES public.organizations(id) ON DELETE CASCADE;


--
-- Name: conversation_assignment_events conversation_assignment_events_previous_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.conversation_assignment_events
    ADD CONSTRAINT conversation_assignment_events_previous_user_id_fkey FOREIGN KEY (previous_user_id) REFERENCES public.users(id) ON DELETE SET NULL;


--
-- Name: conversation_escalations conversation_escalations_conversation_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.conversation_escalations
    ADD CONSTRAINT conversation_escalations_conversation_id_fkey FOREIGN KEY (conversation_id) REFERENCES public.conversations(id) ON DELETE CASCADE;


--
-- Name: conversation_escalations conversation_escalations_org_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.conversation_escalations
    ADD CONSTRAINT conversation_escalations_org_id_fkey FOREIGN KEY (org_id) REFERENCES public.organizations(id) ON DELETE CASCADE;


--
-- Name: conversation_escalations conversation_escalations_rule_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.conversation_escalations
    ADD CONSTRAINT conversation_escalations_rule_id_fkey FOREIGN KEY (rule_id) REFERENCES public.escalation_rules(id) ON DELETE SET NULL;


--
-- Name: conversation_escalations conversation_escalations_source_message_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.conversation_escalations
    ADD CONSTRAINT conversation_escalations_source_message_id_fkey FOREIGN KEY (source_message_id) REFERENCES public.messages(id) ON DELETE CASCADE;


--
-- Name: conversation_escalations conversation_escalations_workflow_run_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.conversation_escalations
    ADD CONSTRAINT conversation_escalations_workflow_run_id_fkey FOREIGN KEY (workflow_run_id) REFERENCES public.workflow_runs(id) ON DELETE SET NULL;


--
-- Name: conversations conversations_account_org_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.conversations
    ADD CONSTRAINT conversations_account_org_fkey FOREIGN KEY (account_id, org_id) REFERENCES public.channel_accounts(id, org_id) ON DELETE CASCADE;


--
-- Name: conversations conversations_assignee_org_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.conversations
    ADD CONSTRAINT conversations_assignee_org_fkey FOREIGN KEY (org_id, assignee_user_id) REFERENCES public.organization_memberships(org_id, user_id) ON DELETE SET NULL (assignee_user_id);


--
-- Name: conversations conversations_customer_org_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.conversations
    ADD CONSTRAINT conversations_customer_org_fkey FOREIGN KEY (customer_id, org_id) REFERENCES public.customers(id, org_id) ON DELETE SET NULL (customer_id);


--
-- Name: conversations conversations_org_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.conversations
    ADD CONSTRAINT conversations_org_id_fkey FOREIGN KEY (org_id) REFERENCES public.organizations(id) ON DELETE CASCADE;


--
-- Name: customer_identities customer_identities_customer_org_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.customer_identities
    ADD CONSTRAINT customer_identities_customer_org_fkey FOREIGN KEY (customer_id, org_id) REFERENCES public.customers(id, org_id) ON DELETE CASCADE;


--
-- Name: customer_identities customer_identities_org_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.customer_identities
    ADD CONSTRAINT customer_identities_org_id_fkey FOREIGN KEY (org_id) REFERENCES public.organizations(id) ON DELETE CASCADE;


--
-- Name: customers customers_merged_into_org_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.customers
    ADD CONSTRAINT customers_merged_into_org_fkey FOREIGN KEY (merged_into, org_id) REFERENCES public.customers(id, org_id) ON DELETE SET NULL (merged_into);


--
-- Name: customers customers_org_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.customers
    ADD CONSTRAINT customers_org_id_fkey FOREIGN KEY (org_id) REFERENCES public.organizations(id) ON DELETE CASCADE;


--
-- Name: delivery_reconciliation_events delivery_reconciliation_events_actor_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.delivery_reconciliation_events
    ADD CONSTRAINT delivery_reconciliation_events_actor_user_id_fkey FOREIGN KEY (actor_user_id) REFERENCES public.users(id) ON DELETE SET NULL;


--
-- Name: delivery_reconciliation_events delivery_reconciliation_events_message_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.delivery_reconciliation_events
    ADD CONSTRAINT delivery_reconciliation_events_message_id_fkey FOREIGN KEY (message_id) REFERENCES public.messages(id) ON DELETE CASCADE;


--
-- Name: delivery_reconciliation_events delivery_reconciliation_events_org_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.delivery_reconciliation_events
    ADD CONSTRAINT delivery_reconciliation_events_org_id_fkey FOREIGN KEY (org_id) REFERENCES public.organizations(id) ON DELETE CASCADE;


--
-- Name: drafts drafts_conversation_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.drafts
    ADD CONSTRAINT drafts_conversation_id_fkey FOREIGN KEY (conversation_id) REFERENCES public.conversations(id) ON DELETE CASCADE;


--
-- Name: drafts drafts_created_by_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.drafts
    ADD CONSTRAINT drafts_created_by_fkey FOREIGN KEY (created_by) REFERENCES public.users(id) ON DELETE SET NULL;


--
-- Name: drafts drafts_org_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.drafts
    ADD CONSTRAINT drafts_org_id_fkey FOREIGN KEY (org_id) REFERENCES public.organizations(id) ON DELETE CASCADE;


--
-- Name: drafts drafts_reviewed_by_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.drafts
    ADD CONSTRAINT drafts_reviewed_by_fkey FOREIGN KEY (reviewed_by) REFERENCES public.users(id) ON DELETE SET NULL;


--
-- Name: drafts drafts_sent_message_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.drafts
    ADD CONSTRAINT drafts_sent_message_id_fkey FOREIGN KEY (sent_message_id) REFERENCES public.messages(id) ON DELETE SET NULL;


--
-- Name: drafts drafts_source_message_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.drafts
    ADD CONSTRAINT drafts_source_message_id_fkey FOREIGN KEY (source_message_id) REFERENCES public.messages(id) ON DELETE SET NULL;


--
-- Name: email_reply_templates email_reply_templates_created_by_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.email_reply_templates
    ADD CONSTRAINT email_reply_templates_created_by_fkey FOREIGN KEY (created_by) REFERENCES public.users(id) ON DELETE SET NULL;


--
-- Name: email_reply_templates email_reply_templates_org_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.email_reply_templates
    ADD CONSTRAINT email_reply_templates_org_id_fkey FOREIGN KEY (org_id) REFERENCES public.organizations(id) ON DELETE CASCADE;


--
-- Name: escalation_rules escalation_rules_org_assignee_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.escalation_rules
    ADD CONSTRAINT escalation_rules_org_assignee_fkey FOREIGN KEY (org_id, assigned_user_id) REFERENCES public.organization_memberships(org_id, user_id) ON DELETE SET NULL (assigned_user_id);


--
-- Name: escalation_rules escalation_rules_org_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.escalation_rules
    ADD CONSTRAINT escalation_rules_org_id_fkey FOREIGN KEY (org_id) REFERENCES public.organizations(id) ON DELETE CASCADE;


--
-- Name: knowledge_events knowledge_events_actor_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.knowledge_events
    ADD CONSTRAINT knowledge_events_actor_user_id_fkey FOREIGN KEY (actor_user_id) REFERENCES public.users(id) ON DELETE SET NULL;


--
-- Name: knowledge_events knowledge_events_item_org_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.knowledge_events
    ADD CONSTRAINT knowledge_events_item_org_fkey FOREIGN KEY (item_id, org_id) REFERENCES public.knowledge_items(id, org_id) ON DELETE CASCADE;


--
-- Name: knowledge_events knowledge_events_org_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.knowledge_events
    ADD CONSTRAINT knowledge_events_org_id_fkey FOREIGN KEY (org_id) REFERENCES public.organizations(id) ON DELETE CASCADE;


--
-- Name: knowledge_items knowledge_items_approved_by_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.knowledge_items
    ADD CONSTRAINT knowledge_items_approved_by_fkey FOREIGN KEY (approved_by) REFERENCES public.users(id) ON DELETE SET NULL;


--
-- Name: knowledge_items knowledge_items_created_by_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.knowledge_items
    ADD CONSTRAINT knowledge_items_created_by_fkey FOREIGN KEY (created_by) REFERENCES public.users(id) ON DELETE SET NULL;


--
-- Name: knowledge_items knowledge_items_org_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.knowledge_items
    ADD CONSTRAINT knowledge_items_org_id_fkey FOREIGN KEY (org_id) REFERENCES public.organizations(id) ON DELETE CASCADE;


--
-- Name: knowledge_items knowledge_parent_org_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.knowledge_items
    ADD CONSTRAINT knowledge_parent_org_fkey FOREIGN KEY (supersedes_id, org_id) REFERENCES public.knowledge_items(id, org_id) ON DELETE CASCADE;


--
-- Name: lead_events lead_events_actor_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.lead_events
    ADD CONSTRAINT lead_events_actor_user_id_fkey FOREIGN KEY (actor_user_id) REFERENCES public.users(id) ON DELETE SET NULL;


--
-- Name: lead_events lead_events_lead_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.lead_events
    ADD CONSTRAINT lead_events_lead_id_fkey FOREIGN KEY (lead_id) REFERENCES public.leads(id) ON DELETE CASCADE;


--
-- Name: lead_events lead_events_lead_org_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.lead_events
    ADD CONSTRAINT lead_events_lead_org_fkey FOREIGN KEY (lead_id, org_id) REFERENCES public.leads(id, org_id) ON DELETE CASCADE;


--
-- Name: lead_events lead_events_org_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.lead_events
    ADD CONSTRAINT lead_events_org_id_fkey FOREIGN KEY (org_id) REFERENCES public.organizations(id) ON DELETE CASCADE;


--
-- Name: leads leads_conversation_org_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.leads
    ADD CONSTRAINT leads_conversation_org_fkey FOREIGN KEY (conversation_id, org_id) REFERENCES public.conversations(id, org_id) ON DELETE RESTRICT;


--
-- Name: leads leads_created_by_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.leads
    ADD CONSTRAINT leads_created_by_fkey FOREIGN KEY (created_by) REFERENCES public.users(id) ON DELETE SET NULL;


--
-- Name: leads leads_org_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.leads
    ADD CONSTRAINT leads_org_id_fkey FOREIGN KEY (org_id) REFERENCES public.organizations(id) ON DELETE CASCADE;


--
-- Name: leads leads_owner_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.leads
    ADD CONSTRAINT leads_owner_user_id_fkey FOREIGN KEY (owner_user_id) REFERENCES public.users(id) ON DELETE SET NULL;


--
-- Name: message_attachments message_attachments_conversation_org_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.message_attachments
    ADD CONSTRAINT message_attachments_conversation_org_fkey FOREIGN KEY (conversation_id, org_id) REFERENCES public.conversations(id, org_id) ON DELETE CASCADE;


--
-- Name: message_attachments message_attachments_message_org_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.message_attachments
    ADD CONSTRAINT message_attachments_message_org_fkey FOREIGN KEY (message_id, org_id) REFERENCES public.messages(id, org_id) ON DELETE CASCADE;


--
-- Name: message_attachments message_attachments_org_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.message_attachments
    ADD CONSTRAINT message_attachments_org_id_fkey FOREIGN KEY (org_id) REFERENCES public.organizations(id) ON DELETE CASCADE;


--
-- Name: message_attachments message_attachments_uploader_org_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.message_attachments
    ADD CONSTRAINT message_attachments_uploader_org_fkey FOREIGN KEY (org_id, uploaded_by) REFERENCES public.organization_memberships(org_id, user_id) ON DELETE CASCADE;


--
-- Name: message_templates message_templates_account_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.message_templates
    ADD CONSTRAINT message_templates_account_id_fkey FOREIGN KEY (account_id) REFERENCES public.channel_accounts(id) ON DELETE CASCADE;


--
-- Name: message_templates message_templates_org_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.message_templates
    ADD CONSTRAINT message_templates_org_id_fkey FOREIGN KEY (org_id) REFERENCES public.organizations(id) ON DELETE CASCADE;


--
-- Name: messages messages_conversation_account_org_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.messages
    ADD CONSTRAINT messages_conversation_account_org_fkey FOREIGN KEY (conversation_id, org_id, account_id) REFERENCES public.conversations(id, org_id, account_id) ON DELETE CASCADE;


--
-- Name: messages messages_org_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.messages
    ADD CONSTRAINT messages_org_id_fkey FOREIGN KEY (org_id) REFERENCES public.organizations(id) ON DELETE CASCADE;


--
-- Name: notifications notifications_conversation_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.notifications
    ADD CONSTRAINT notifications_conversation_id_fkey FOREIGN KEY (conversation_id) REFERENCES public.conversations(id) ON DELETE CASCADE;


--
-- Name: notifications notifications_org_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.notifications
    ADD CONSTRAINT notifications_org_id_fkey FOREIGN KEY (org_id) REFERENCES public.organizations(id) ON DELETE CASCADE;


--
-- Name: notifications notifications_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.notifications
    ADD CONSTRAINT notifications_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;


--
-- Name: notifications notifications_user_membership_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.notifications
    ADD CONSTRAINT notifications_user_membership_fkey FOREIGN KEY (org_id, user_id) REFERENCES public.organization_memberships(org_id, user_id) ON DELETE CASCADE;


--
-- Name: organization_memberships organization_memberships_invited_by_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.organization_memberships
    ADD CONSTRAINT organization_memberships_invited_by_fkey FOREIGN KEY (invited_by) REFERENCES public.users(id) ON DELETE SET NULL;


--
-- Name: organization_memberships organization_memberships_org_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.organization_memberships
    ADD CONSTRAINT organization_memberships_org_id_fkey FOREIGN KEY (org_id) REFERENCES public.organizations(id) ON DELETE CASCADE;


--
-- Name: organization_memberships organization_memberships_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.organization_memberships
    ADD CONSTRAINT organization_memberships_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;


--
-- Name: provider_events provider_events_account_org_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.provider_events
    ADD CONSTRAINT provider_events_account_org_fkey FOREIGN KEY (account_id, org_id) REFERENCES public.channel_accounts(id, org_id) ON DELETE SET NULL (account_id);


--
-- Name: provider_events provider_events_org_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.provider_events
    ADD CONSTRAINT provider_events_org_id_fkey FOREIGN KEY (org_id) REFERENCES public.organizations(id) ON DELETE CASCADE;


--
-- Name: provider_sync_state provider_sync_state_account_org_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.provider_sync_state
    ADD CONSTRAINT provider_sync_state_account_org_fkey FOREIGN KEY (account_id, org_id) REFERENCES public.channel_accounts(id, org_id) ON DELETE CASCADE;


--
-- Name: provider_sync_state provider_sync_state_org_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.provider_sync_state
    ADD CONSTRAINT provider_sync_state_org_id_fkey FOREIGN KEY (org_id) REFERENCES public.organizations(id) ON DELETE CASCADE;


--
-- Name: saved_views saved_views_created_by_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.saved_views
    ADD CONSTRAINT saved_views_created_by_fkey FOREIGN KEY (created_by) REFERENCES public.users(id) ON DELETE SET NULL;


--
-- Name: saved_views saved_views_org_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.saved_views
    ADD CONSTRAINT saved_views_org_id_fkey FOREIGN KEY (org_id) REFERENCES public.organizations(id) ON DELETE CASCADE;


--
-- Name: saved_views saved_views_owner_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.saved_views
    ADD CONSTRAINT saved_views_owner_user_id_fkey FOREIGN KEY (owner_user_id) REFERENCES public.users(id) ON DELETE CASCADE;


--
-- Name: transactional_email_suppressions transactional_email_suppressions_sns_message_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.transactional_email_suppressions
    ADD CONSTRAINT transactional_email_suppressions_sns_message_id_fkey FOREIGN KEY (sns_message_id) REFERENCES public.transactional_email_events(sns_message_id);


--
-- Name: workflow_runs workflow_runs_conversation_org_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workflow_runs
    ADD CONSTRAINT workflow_runs_conversation_org_fkey FOREIGN KEY (conversation_id, org_id) REFERENCES public.conversations(id, org_id) ON DELETE SET NULL (conversation_id);


--
-- Name: workflow_runs workflow_runs_message_org_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workflow_runs
    ADD CONSTRAINT workflow_runs_message_org_fkey FOREIGN KEY (source_message_id, org_id) REFERENCES public.messages(id, org_id) ON DELETE CASCADE;


--
-- Name: workflow_runs workflow_runs_org_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workflow_runs
    ADD CONSTRAINT workflow_runs_org_id_fkey FOREIGN KEY (org_id) REFERENCES public.organizations(id) ON DELETE CASCADE;


--
-- Name: workflow_runs workflow_runs_retried_by_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workflow_runs
    ADD CONSTRAINT workflow_runs_retried_by_user_id_fkey FOREIGN KEY (retried_by_user_id) REFERENCES public.users(id) ON DELETE SET NULL;


--
-- Name: workflow_runs workflow_runs_retry_parent_org_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workflow_runs
    ADD CONSTRAINT workflow_runs_retry_parent_org_fkey FOREIGN KEY (retry_of_run_id, org_id) REFERENCES public.workflow_runs(id, org_id) ON DELETE CASCADE;


--
-- Name: workflow_runs workflow_runs_version_org_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workflow_runs
    ADD CONSTRAINT workflow_runs_version_org_fkey FOREIGN KEY (workflow_version_id, org_id) REFERENCES public.workflow_versions(id, org_id) ON DELETE CASCADE;


--
-- Name: workflow_runs workflow_runs_workflow_org_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workflow_runs
    ADD CONSTRAINT workflow_runs_workflow_org_fkey FOREIGN KEY (workflow_id, org_id) REFERENCES public.workflows(id, org_id) ON DELETE CASCADE;


--
-- Name: workflow_versions workflow_versions_created_by_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workflow_versions
    ADD CONSTRAINT workflow_versions_created_by_fkey FOREIGN KEY (created_by) REFERENCES public.users(id) ON DELETE SET NULL;


--
-- Name: workflow_versions workflow_versions_org_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workflow_versions
    ADD CONSTRAINT workflow_versions_org_id_fkey FOREIGN KEY (org_id) REFERENCES public.organizations(id) ON DELETE CASCADE;


--
-- Name: workflow_versions workflow_versions_published_by_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workflow_versions
    ADD CONSTRAINT workflow_versions_published_by_fkey FOREIGN KEY (published_by) REFERENCES public.users(id) ON DELETE SET NULL;


--
-- Name: workflow_versions workflow_versions_workflow_org_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workflow_versions
    ADD CONSTRAINT workflow_versions_workflow_org_fkey FOREIGN KEY (workflow_id, org_id) REFERENCES public.workflows(id, org_id) ON DELETE CASCADE;


--
-- Name: workflows workflows_created_by_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workflows
    ADD CONSTRAINT workflows_created_by_fkey FOREIGN KEY (created_by) REFERENCES public.users(id) ON DELETE SET NULL;


--
-- Name: workflows workflows_current_version_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workflows
    ADD CONSTRAINT workflows_current_version_fkey FOREIGN KEY (current_version_id, org_id) REFERENCES public.workflow_versions(id, org_id) ON DELETE SET NULL (current_version_id);


--
-- Name: workflows workflows_org_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workflows
    ADD CONSTRAINT workflows_org_id_fkey FOREIGN KEY (org_id) REFERENCES public.organizations(id) ON DELETE CASCADE;


--
-- Name: workspace_invitations workspace_invitations_accepted_by_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workspace_invitations
    ADD CONSTRAINT workspace_invitations_accepted_by_fkey FOREIGN KEY (accepted_by) REFERENCES public.users(id);


--
-- Name: workspace_invitations workspace_invitations_created_by_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workspace_invitations
    ADD CONSTRAINT workspace_invitations_created_by_fkey FOREIGN KEY (created_by) REFERENCES public.users(id);


--
-- Name: workspace_invitations workspace_invitations_org_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workspace_invitations
    ADD CONSTRAINT workspace_invitations_org_id_fkey FOREIGN KEY (org_id) REFERENCES public.organizations(id) ON DELETE CASCADE;


-- Application data is served by the Go API. Do not expose public-schema tables
-- or callable functions through Supabase's Data API roles. Roles are optional
-- on local PostgreSQL, so only revoke privileges for roles that exist.
REVOKE ALL PRIVILEGES ON ALL TABLES IN SCHEMA public FROM PUBLIC;
REVOKE ALL PRIVILEGES ON ALL SEQUENCES IN SCHEMA public FROM PUBLIC;
REVOKE ALL PRIVILEGES ON ALL FUNCTIONS IN SCHEMA public FROM PUBLIC;

DO $$
DECLARE
    role_name text;
BEGIN
    FOREACH role_name IN ARRAY ARRAY['anon', 'authenticated', 'service_role'] LOOP
        IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = role_name) THEN
            EXECUTE format('REVOKE ALL PRIVILEGES ON ALL TABLES IN SCHEMA public FROM %I', role_name);
            EXECUTE format('REVOKE ALL PRIVILEGES ON ALL SEQUENCES IN SCHEMA public FROM %I', role_name);
            EXECUTE format('REVOKE ALL PRIVILEGES ON ALL FUNCTIONS IN SCHEMA public FROM %I', role_name);
            EXECUTE format('ALTER DEFAULT PRIVILEGES IN SCHEMA public REVOKE ALL ON TABLES FROM %I', role_name);
            EXECUTE format('ALTER DEFAULT PRIVILEGES IN SCHEMA public REVOKE ALL ON SEQUENCES FROM %I', role_name);
            EXECUTE format('ALTER DEFAULT PRIVILEGES IN SCHEMA public REVOKE ALL ON FUNCTIONS FROM %I', role_name);
        END IF;
    END LOOP;
END;
$$;

ALTER DEFAULT PRIVILEGES IN SCHEMA public REVOKE ALL ON TABLES FROM PUBLIC;
ALTER DEFAULT PRIVILEGES IN SCHEMA public REVOKE ALL ON SEQUENCES FROM PUBLIC;
ALTER DEFAULT PRIVILEGES IN SCHEMA public REVOKE ALL ON FUNCTIONS FROM PUBLIC;
