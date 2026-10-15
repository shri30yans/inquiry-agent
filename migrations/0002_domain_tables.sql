-- Application data model: workspaces, channels, contacts, inbox, assistant,
-- knowledge, pipeline, automations, and durable delivery state.
CREATE TABLE public.assistant_draft_attempts (
    source_message_id uuid NOT NULL,
    org_id uuid NOT NULL,
    attempts integer NOT NULL,
    last_error text NOT NULL,
    next_attempt_at timestamp with time zone NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT assistant_draft_attempts_attempts_check CHECK ((attempts > 0)),
    CONSTRAINT assistant_draft_attempts_last_error_check CHECK ((char_length(last_error) <= 500))
);

CREATE TABLE public.assistant_channel_policies (
    org_id uuid NOT NULL,
    channel text NOT NULL,
    instructions text DEFAULT ''::text NOT NULL,
    reply_mode text DEFAULT 'off'::text NOT NULL,
    handoff_message text DEFAULT 'I’m checking with our team and will get back to you.'::text NOT NULL,
    updated_by uuid,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT assistant_channel_policies_channel_check CHECK (channel = ANY (ARRAY['email'::text, 'whatsapp'::text])),
    CONSTRAINT assistant_channel_policies_handoff_message_check CHECK (((length(btrim(handoff_message)) >= 1) AND (length(btrim(handoff_message)) <= 500))),
    CONSTRAINT assistant_channel_policies_instructions_check CHECK (char_length(instructions) <= 4000),
    CONSTRAINT assistant_channel_policies_reply_mode_check CHECK ((reply_mode = ANY (ARRAY['off'::text, 'draft_only'::text, 'safe_auto'::text])))
);

CREATE TABLE public.audit_events (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    org_id uuid NOT NULL,
    actor_type text NOT NULL,
    actor_id text,
    action text NOT NULL,
    target_type text NOT NULL,
    target_id uuid NOT NULL,
    outcome text DEFAULT 'succeeded'::text NOT NULL,
    reason text,
    correlation_id text,
    request_id text,
    metadata jsonb DEFAULT '{}'::jsonb NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT audit_events_action_length_check CHECK ((char_length(action) <= 200)),
    CONSTRAINT audit_events_actor_type_check CHECK ((actor_type = ANY (ARRAY['user'::text, 'worker'::text, 'agent'::text, 'system'::text, 'provider'::text, 'approval'::text]))),
    CONSTRAINT audit_events_no_blank_action CHECK ((btrim(action) <> ''::text)),
    CONSTRAINT audit_events_outcome_check CHECK ((outcome = ANY (ARRAY['succeeded'::text, 'failed'::text, 'denied'::text, 'unknown'::text])))
);

CREATE TABLE public.background_jobs (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    job_type text NOT NULL,
    payload jsonb DEFAULT '{}'::jsonb NOT NULL,
    payload_hash bytea NOT NULL,
    idempotency_key text NOT NULL,
    status text DEFAULT 'queued'::text NOT NULL,
    attempts integer DEFAULT 0 NOT NULL,
    max_attempts integer DEFAULT 8 NOT NULL,
    available_at timestamp with time zone DEFAULT now() NOT NULL,
    locked_by text,
    lease_token uuid,
    lease_until timestamp with time zone,
    last_error text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    completed_at timestamp with time zone,
    CONSTRAINT background_jobs_attempts_check CHECK ((attempts >= 0)),
    CONSTRAINT background_jobs_check CHECK ((((status = 'running'::text) AND (locked_by IS NOT NULL) AND (lease_token IS NOT NULL) AND (lease_until IS NOT NULL)) OR ((status <> 'running'::text) AND (locked_by IS NULL) AND (lease_token IS NULL) AND (lease_until IS NULL)))),
    CONSTRAINT background_jobs_check1 CHECK (((status = 'completed'::text) = (completed_at IS NOT NULL))),
    CONSTRAINT background_jobs_idempotency_key_check CHECK (((length(idempotency_key) >= 1) AND (length(idempotency_key) <= 240))),
    CONSTRAINT background_jobs_job_type_check CHECK (((length(job_type) >= 1) AND (length(job_type) <= 120))),
    CONSTRAINT background_jobs_max_attempts_check CHECK (((max_attempts >= 1) AND (max_attempts <= 20))),
    CONSTRAINT background_jobs_payload_check CHECK ((jsonb_typeof(payload) = 'object'::text)),
    CONSTRAINT background_jobs_payload_hash_check CHECK ((octet_length(payload_hash) = 32)),
    CONSTRAINT background_jobs_status_check CHECK ((status = ANY (ARRAY['queued'::text, 'retry'::text, 'running'::text, 'completed'::text, 'dead'::text])))
);

CREATE TABLE public.channel_accounts (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    org_id uuid NOT NULL,
    channel text NOT NULL,
    provider text NOT NULL,
    status text DEFAULT 'needs_attention'::text NOT NULL,
    display_name text DEFAULT ''::text NOT NULL,
    from_address public.citext NOT NULL,
    reply_to public.citext,
    bcc_address public.citext,
    signature_text text DEFAULT ''::text NOT NULL,
    capabilities jsonb DEFAULT '{}'::jsonb NOT NULL,
    settings jsonb DEFAULT '{}'::jsonb NOT NULL,
    last_error text,
    last_error_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    inbox_status text DEFAULT 'not_connected'::text NOT NULL,
    outbox_status text DEFAULT 'not_connected'::text NOT NULL,
    CONSTRAINT channel_accounts_active_needs_settings CHECK (((status <> 'active'::text) OR (settings <> '{}'::jsonb))),
    CONSTRAINT channel_accounts_channel_check CHECK ((channel = ANY (ARRAY['email'::text, 'whatsapp'::text]))),
    CONSTRAINT channel_accounts_email_directions_check CHECK ((((channel = 'email'::text) AND ((status <> 'active'::text) OR (inbox_status = 'connected'::text))) OR ((channel <> 'email'::text) AND (inbox_status = 'not_connected'::text) AND (outbox_status = 'not_connected'::text)))),
    CONSTRAINT channel_accounts_inbox_status_check CHECK ((inbox_status = ANY (ARRAY['not_connected'::text, 'connected'::text, 'needs_attention'::text]))),
    CONSTRAINT channel_accounts_outbox_status_check CHECK ((outbox_status = ANY (ARRAY['not_connected'::text, 'connected'::text, 'needs_attention'::text]))),
    CONSTRAINT channel_accounts_provider_channel_check CHECK ((((channel = 'email'::text) AND (provider = 'imap_smtp'::text)) OR ((channel = 'whatsapp'::text) AND (provider = 'whatsapp_cloud'::text)))),
    CONSTRAINT channel_accounts_status_check CHECK ((status = ANY (ARRAY['unverified'::text, 'needs_attention'::text, 'active'::text, 'disabled'::text])))
);

CREATE TABLE public.channel_credentials (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    account_id uuid NOT NULL,
    credential_key text NOT NULL,
    secret_ciphertext text DEFAULT ''::text NOT NULL,
    refresh_ciphertext text DEFAULT ''::text NOT NULL,
    expires_at timestamp with time zone,
    scopes text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT channel_credentials_has_material CHECK (((secret_ciphertext <> ''::text) OR (refresh_ciphertext <> ''::text)))
);

CREATE TABLE public.conversation_assignment_events (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    org_id uuid NOT NULL,
    conversation_id uuid NOT NULL,
    previous_user_id uuid,
    assigned_user_id uuid,
    actor_user_id uuid,
    source text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT conversation_assignment_events_source_check CHECK ((source = ANY (ARRAY['manual'::text, 'escalation'::text, 'automation'::text])))
);

CREATE TABLE public.conversation_escalations (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    org_id uuid NOT NULL,
    conversation_id uuid NOT NULL,
    source_message_id uuid NOT NULL,
    rule_id uuid,
    reason text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    sla_due_at timestamp with time zone,
    sla_notified_at timestamp with time zone,
    workflow_run_id uuid
);

CREATE TABLE public.conversations (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    org_id uuid NOT NULL,
    account_id uuid NOT NULL,
    channel text NOT NULL,
    provider_thread_id text,
    subject text DEFAULT ''::text NOT NULL,
    customer_id uuid,
    status text DEFAULT 'open'::text NOT NULL,
    assignee_user_id uuid,
    human_takeover boolean DEFAULT false NOT NULL,
    unread_count integer DEFAULT 0 NOT NULL,
    message_count integer DEFAULT 0 NOT NULL,
    last_message_at timestamp with time zone,
    first_inbound_at timestamp with time zone,
    resolved_at timestamp with time zone,
    label text,
    snoozed_until timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT conversations_channel_check CHECK ((channel = ANY (ARRAY['email'::text, 'whatsapp'::text]))),
    CONSTRAINT conversations_message_count_check CHECK ((message_count >= 0)),
    CONSTRAINT conversations_resolve_is_terminal CHECK (((status = 'resolved'::text) = (resolved_at IS NOT NULL))),
    CONSTRAINT conversations_status_check CHECK ((status = ANY (ARRAY['open'::text, 'waiting_customer'::text, 'pending_approval'::text, 'needs_attention'::text, 'resolved'::text, 'archived'::text]))),
    CONSTRAINT conversations_unread_count_check CHECK ((unread_count >= 0))
);

CREATE TABLE public.customer_identities (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    org_id uuid NOT NULL,
    customer_id uuid NOT NULL,
    kind text NOT NULL,
    value text NOT NULL,
    raw_value text NOT NULL,
    channel text,
    verified_by text DEFAULT 'system'::text NOT NULL,
    verified_at timestamp with time zone,
    confidence numeric(4,3) DEFAULT 1.000 NOT NULL,
    first_seen_at timestamp with time zone DEFAULT now() NOT NULL,
    last_seen_at timestamp with time zone DEFAULT now() NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT customer_identities_channel_check CHECK ((channel = ANY (ARRAY['email'::text, 'whatsapp'::text, 'manual'::text, 'import'::text]))),
    CONSTRAINT customer_identities_confidence_check CHECK (((confidence >= (0)::numeric) AND (confidence <= (1)::numeric))),
    CONSTRAINT customer_identities_kind_check CHECK ((kind = ANY (ARRAY['email'::text, 'phone'::text, 'provider_id'::text, 'handle'::text]))),
    CONSTRAINT customer_identities_value_not_blank CHECK ((btrim(value) <> ''::text)),
    CONSTRAINT customer_identities_verified_by_check CHECK ((verified_by = ANY (ARRAY['system'::text, 'user'::text, 'provider'::text]))),
    CONSTRAINT customer_identities_verified_needs_time CHECK (((verified_by = 'system'::text) OR (verified_at IS NOT NULL)))
);

CREATE TABLE public.customers (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    org_id uuid NOT NULL,
    display_name text DEFAULT ''::text NOT NULL,
    company text DEFAULT ''::text NOT NULL,
    notes text DEFAULT ''::text NOT NULL,
    source_channel text,
    status text DEFAULT 'active'::text NOT NULL,
    merged_into uuid,
    merged_at timestamp with time zone,
    merge_reason text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    tags text[] DEFAULT ARRAY[]::text[] NOT NULL,
    custom_fields jsonb DEFAULT '{}'::jsonb NOT NULL,
    CONSTRAINT customers_custom_fields_check CHECK ((jsonb_typeof(custom_fields) = 'object'::text)),
    CONSTRAINT customers_merge_is_terminal CHECK (((merged_into IS NULL) = (merged_at IS NULL))),
    CONSTRAINT customers_not_self_merge CHECK (((merged_into IS NULL) OR (merged_into <> id))),
    CONSTRAINT customers_source_channel_check CHECK ((source_channel = ANY (ARRAY['email'::text, 'whatsapp'::text, 'manual'::text, 'import'::text, 'workflow'::text]))),
    CONSTRAINT customers_status_check CHECK ((status = ANY (ARRAY['active'::text, 'archived'::text])))
);

CREATE TABLE public.delivery_reconciliation_events (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    org_id uuid NOT NULL,
    message_id uuid NOT NULL,
    actor_user_id uuid,
    previous_status text NOT NULL,
    resolved_status text NOT NULL,
    reason text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT delivery_reconciliation_events_previous_status_check CHECK ((previous_status = 'unknown'::text)),
    CONSTRAINT delivery_reconciliation_events_reason_check CHECK (((char_length(TRIM(BOTH FROM reason)) >= 1) AND (char_length(TRIM(BOTH FROM reason)) <= 1000))),
    CONSTRAINT delivery_reconciliation_events_resolved_status_check CHECK ((resolved_status = ANY (ARRAY['delivered'::text, 'failed'::text])))
);

CREATE TABLE public.drafts (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    org_id uuid NOT NULL,
    conversation_id uuid NOT NULL,
    channel text NOT NULL,
    kind text DEFAULT 'reply'::text NOT NULL,
    status text DEFAULT 'proposed'::text NOT NULL,
    subject text DEFAULT ''::text NOT NULL,
    body_text text NOT NULL,
    body_html text,
    recipients jsonb DEFAULT '{}'::jsonb NOT NULL,
    source text DEFAULT 'agent'::text NOT NULL,
    category text,
    confidence numeric(4,3),
    rationale text DEFAULT ''::text NOT NULL,
    unanswered_questions text[] DEFAULT ARRAY[]::text[] NOT NULL,
    created_by uuid,
    reviewed_by uuid,
    reviewed_at timestamp with time zone,
    rejection_reason text,
    sent_message_id uuid,
    content_hash text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    source_message_id uuid,
    knowledge_context jsonb DEFAULT '[]'::jsonb NOT NULL,
    reply_intent text DEFAULT 'review'::text NOT NULL,
    auto_reply_state text DEFAULT 'not_applicable'::text NOT NULL,
    auto_request_id uuid,
    CONSTRAINT drafts_auto_reply_queue_requires_proposed CHECK (((auto_reply_state <> ALL (ARRAY['queued'::text, 'sending'::text])) OR (status = 'proposed'::text))),
    CONSTRAINT drafts_auto_reply_request_required CHECK (((auto_reply_state <> ALL (ARRAY['queued'::text, 'sending'::text, 'sent'::text])) OR (auto_request_id IS NOT NULL))),
    CONSTRAINT drafts_auto_reply_sent_is_complete CHECK (((auto_reply_state <> 'sent'::text) OR ((status = 'sent'::text) AND (sent_message_id IS NOT NULL)))),
    CONSTRAINT drafts_auto_reply_state_check CHECK ((auto_reply_state = ANY (ARRAY['not_applicable'::text, 'queued'::text, 'sending'::text, 'sent'::text, 'failed'::text, 'unknown'::text, 'skipped'::text]))),
    CONSTRAINT drafts_auto_reply_unknown_is_cancelled CHECK (((auto_reply_state <> 'unknown'::text) OR (status = 'cancelled'::text))),
    CONSTRAINT drafts_body_not_blank CHECK ((btrim(body_text) <> ''::text)),
    CONSTRAINT drafts_channel_check CHECK ((channel = ANY (ARRAY['email'::text, 'whatsapp'::text]))),
    CONSTRAINT drafts_confidence_check CHECK (((confidence IS NULL) OR ((confidence >= (0)::numeric) AND (confidence <= (1)::numeric)))),
    CONSTRAINT drafts_content_hash_check CHECK ((content_hash ~ '^[a-f0-9]{64}$'::text)),
    CONSTRAINT drafts_kind_check CHECK ((kind = ANY (ARRAY['reply'::text, 'new_message'::text, 'document_change'::text]))),
    CONSTRAINT drafts_knowledge_context_check CHECK ((jsonb_typeof(knowledge_context) = 'array'::text)),
    CONSTRAINT drafts_reply_intent_check CHECK ((reply_intent = ANY (ARRAY['answer'::text, 'clarification'::text, 'team_followup'::text, 'review'::text]))),
    CONSTRAINT drafts_review_needs_human CHECK (((status <> ALL (ARRAY['approved'::text, 'rejected'::text])) OR ((reviewed_by IS NOT NULL) AND (reviewed_at IS NOT NULL)))),
    CONSTRAINT drafts_sent_needs_message CHECK (((status <> 'sent'::text) OR (sent_message_id IS NOT NULL))),
    CONSTRAINT drafts_source_check CHECK ((source = ANY (ARRAY['agent'::text, 'human'::text, 'agent_edited_by_human'::text]))),
    CONSTRAINT drafts_status_check CHECK ((status = ANY (ARRAY['proposed'::text, 'pending_approval'::text, 'approved'::text, 'edited'::text, 'rejected'::text, 'sent'::text, 'cancelled'::text, 'stale'::text])))
);

CREATE TABLE public.email_reply_templates (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    org_id uuid NOT NULL,
    label public.citext NOT NULL,
    subject text DEFAULT ''::text NOT NULL,
    body_text text NOT NULL,
    created_by uuid,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT email_reply_templates_body_text_check CHECK (((char_length(TRIM(BOTH FROM body_text)) >= 1) AND (char_length(TRIM(BOTH FROM body_text)) <= 10000))),
    CONSTRAINT email_reply_templates_label_check CHECK (((char_length(TRIM(BOTH FROM (label)::text)) >= 1) AND (char_length(TRIM(BOTH FROM (label)::text)) <= 120))),
    CONSTRAINT email_reply_templates_subject_check CHECK ((char_length(subject) <= 998))
);

CREATE TABLE public.escalation_rules (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    org_id uuid NOT NULL,
    name text NOT NULL,
    match_text text NOT NULL,
    assigned_user_id uuid,
    priority smallint DEFAULT 100 NOT NULL,
    enabled boolean DEFAULT true NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    sla_minutes integer DEFAULT 0 NOT NULL,
    CONSTRAINT escalation_rules_match_text_check CHECK (((char_length(TRIM(BOTH FROM match_text)) >= 1) AND (char_length(TRIM(BOTH FROM match_text)) <= 200))),
    CONSTRAINT escalation_rules_name_check CHECK (((char_length(TRIM(BOTH FROM name)) >= 1) AND (char_length(TRIM(BOTH FROM name)) <= 120))),
    CONSTRAINT escalation_rules_priority_check CHECK (((priority >= 0) AND (priority <= 1000))),
    CONSTRAINT escalation_rules_sla_minutes_check CHECK (((sla_minutes >= 0) AND (sla_minutes <= 10080)))
);

CREATE TABLE public.knowledge_events (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    org_id uuid NOT NULL,
    item_id uuid NOT NULL,
    actor_user_id uuid,
    kind text NOT NULL,
    details jsonb DEFAULT '{}'::jsonb NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT knowledge_events_kind_check CHECK ((kind = ANY (ARRAY['created'::text, 'edited'::text, 'published'::text, 'archived'::text, 'superseded'::text])))
);

CREATE TABLE public.knowledge_items (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    org_id uuid NOT NULL,
    series_id uuid DEFAULT gen_random_uuid() NOT NULL,
    version integer DEFAULT 1 NOT NULL,
    supersedes_id uuid,
    kind text DEFAULT 'faq'::text NOT NULL,
    title text NOT NULL,
    body text NOT NULL,
    source_label text DEFAULT ''::text NOT NULL,
    source_url text DEFAULT ''::text NOT NULL,
    tags text[] DEFAULT ARRAY[]::text[] NOT NULL,
    status text DEFAULT 'draft'::text NOT NULL,
    approved_by uuid,
    approved_at timestamp with time zone,
    expires_at timestamp with time zone,
    search_tsv tsvector DEFAULT ''::tsvector NOT NULL,
    created_by uuid,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT knowledge_approval_check CHECK (((status <> 'published'::text) OR ((approved_by IS NOT NULL) AND (approved_at IS NOT NULL)))),
    CONSTRAINT knowledge_items_body_check CHECK (((char_length(TRIM(BOTH FROM body)) >= 1) AND (char_length(TRIM(BOTH FROM body)) <= 12000))),
    CONSTRAINT knowledge_items_kind_check CHECK ((kind = ANY (ARRAY['faq'::text, 'policy'::text, 'pricing'::text, 'product'::text, 'service'::text, 'hours'::text, 'other'::text]))),
    CONSTRAINT knowledge_items_source_label_check CHECK ((char_length(source_label) <= 160)),
    CONSTRAINT knowledge_items_source_url_check CHECK ((char_length(source_url) <= 2000)),
    CONSTRAINT knowledge_items_status_check CHECK ((status = ANY (ARRAY['draft'::text, 'published'::text, 'archived'::text]))),
    CONSTRAINT knowledge_items_title_check CHECK (((char_length(TRIM(BOTH FROM title)) >= 1) AND (char_length(TRIM(BOTH FROM title)) <= 200))),
    CONSTRAINT knowledge_items_version_check CHECK ((version > 0)),
    CONSTRAINT knowledge_no_self_parent CHECK (((supersedes_id IS NULL) OR (supersedes_id <> id)))
);

CREATE TABLE public.lead_events (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    org_id uuid NOT NULL,
    lead_id uuid NOT NULL,
    actor_user_id uuid,
    kind text NOT NULL,
    from_stage text,
    to_stage text,
    details jsonb DEFAULT '{}'::jsonb NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT lead_events_from_stage_check CHECK (((from_stage IS NULL) OR (from_stage = ANY (ARRAY['new'::text, 'qualified'::text, 'proposal'::text, 'negotiation'::text, 'won'::text, 'lost'::text])))),
    CONSTRAINT lead_events_kind_check CHECK ((kind = ANY (ARRAY['created'::text, 'stage_changed'::text, 'details_changed'::text, 'owner_changed'::text]))),
    CONSTRAINT lead_events_to_stage_check CHECK (((to_stage IS NULL) OR (to_stage = ANY (ARRAY['new'::text, 'qualified'::text, 'proposal'::text, 'negotiation'::text, 'won'::text, 'lost'::text]))))
);

CREATE TABLE public.leads (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    org_id uuid NOT NULL,
    title text NOT NULL,
    contact_name text DEFAULT ''::text NOT NULL,
    contact_email public.citext DEFAULT ''::public.citext NOT NULL,
    company text DEFAULT ''::text NOT NULL,
    value_minor bigint,
    currency character(3) DEFAULT 'USD'::bpchar NOT NULL,
    stage text DEFAULT 'new'::text NOT NULL,
    owner_user_id uuid,
    conversation_id uuid,
    next_step text DEFAULT ''::text NOT NULL,
    follow_up_at timestamp with time zone,
    loss_reason text DEFAULT ''::text NOT NULL,
    created_by uuid,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    closed_at timestamp with time zone,
    CONSTRAINT leads_company_check CHECK ((char_length(company) <= 160)),
    CONSTRAINT leads_contact_email_check CHECK ((char_length((contact_email)::text) <= 320)),
    CONSTRAINT leads_contact_name_check CHECK ((char_length(contact_name) <= 160)),
    CONSTRAINT leads_currency_check CHECK ((currency ~ '^[A-Z]{3}$'::text)),
    CONSTRAINT leads_loss_reason_check CHECK ((char_length(loss_reason) <= 500)),
    CONSTRAINT leads_lost_reason_required_check CHECK (((stage <> 'lost'::text) OR (char_length(TRIM(BOTH FROM loss_reason)) > 0))),
    CONSTRAINT leads_next_step_check CHECK ((char_length(next_step) <= 500)),
    CONSTRAINT leads_stage_check CHECK ((stage = ANY (ARRAY['new'::text, 'qualified'::text, 'proposal'::text, 'negotiation'::text, 'won'::text, 'lost'::text]))),
    CONSTRAINT leads_terminal_stage_check CHECK (((stage = ANY (ARRAY['won'::text, 'lost'::text])) = (closed_at IS NOT NULL))),
    CONSTRAINT leads_title_check CHECK (((char_length(TRIM(BOTH FROM title)) >= 1) AND (char_length(TRIM(BOTH FROM title)) <= 200))),
    CONSTRAINT leads_value_minor_check CHECK (((value_minor IS NULL) OR (value_minor >= 0)))
);

CREATE TABLE public.message_attachments (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    org_id uuid NOT NULL,
    conversation_id uuid NOT NULL,
    message_id uuid,
    storage_key uuid,
    filename text NOT NULL,
    content_type text DEFAULT 'application/octet-stream'::text NOT NULL,
    size_bytes bigint DEFAULT 0 NOT NULL,
    checksum_sha256 text,
    inline_display boolean DEFAULT false NOT NULL,
    status text NOT NULL,
    failure_detail text,
    uploaded_by uuid,
    expires_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT message_attachments_checksum_sha256_check CHECK (((checksum_sha256 IS NULL) OR (checksum_sha256 ~ '^[0-9a-f]{64}$'::text))),
    CONSTRAINT message_attachments_filename_check CHECK (((char_length(TRIM(BOTH FROM filename)) >= 1) AND (char_length(TRIM(BOTH FROM filename)) <= 255))),
    CONSTRAINT message_attachments_size_bytes_check CHECK ((size_bytes >= 0)),
    CONSTRAINT message_attachments_state_check CHECK ((((status = ANY (ARRAY['staged'::text, 'sending'::text])) AND (message_id IS NULL) AND (storage_key IS NOT NULL) AND (uploaded_by IS NOT NULL) AND (expires_at IS NOT NULL)) OR ((status <> ALL (ARRAY['staged'::text, 'sending'::text])) AND (message_id IS NOT NULL) AND (expires_at IS NULL)))),
    CONSTRAINT message_attachments_status_check CHECK ((status = ANY (ARRAY['staged'::text, 'sending'::text, 'stored'::text, 'failed'::text, 'too_large'::text]))),
    CONSTRAINT message_attachments_stored_key_check CHECK (((status = ANY (ARRAY['staged'::text, 'sending'::text, 'stored'::text])) = ((storage_key IS NOT NULL) AND (checksum_sha256 IS NOT NULL))))
);

CREATE TABLE public.message_templates (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    org_id uuid NOT NULL,
    account_id uuid NOT NULL,
    label text NOT NULL,
    provider_template_name text NOT NULL,
    language text NOT NULL,
    body_parameter_count smallint DEFAULT 0 NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT message_templates_body_parameter_count_check CHECK (((body_parameter_count >= 0) AND (body_parameter_count <= 20))),
    CONSTRAINT message_templates_label_check CHECK (((char_length(TRIM(BOTH FROM label)) >= 1) AND (char_length(TRIM(BOTH FROM label)) <= 120))),
    CONSTRAINT message_templates_language_check CHECK ((language ~ '^[a-z]{2,3}_[A-Z]{2}$'::text)),
    CONSTRAINT message_templates_provider_template_name_check CHECK ((provider_template_name ~ '^[a-z0-9_]+$'::text))
);

CREATE TABLE public.messages (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    org_id uuid NOT NULL,
    conversation_id uuid NOT NULL,
    account_id uuid NOT NULL,
    direction text NOT NULL,
    channel text NOT NULL,
    provider_message_id text,
    internet_message_id text,
    in_reply_to text,
    thread_references text[] DEFAULT ARRAY[]::text[] NOT NULL,
    headers jsonb DEFAULT '{}'::jsonb NOT NULL,
    from_addr public.citext,
    from_name text DEFAULT ''::text NOT NULL,
    to_addrs public.citext[] DEFAULT ARRAY[]::public.citext[] NOT NULL,
    cc_addrs public.citext[] DEFAULT ARRAY[]::public.citext[] NOT NULL,
    subject text DEFAULT ''::text NOT NULL,
    body_text text DEFAULT ''::text NOT NULL,
    body_html text,
    body_truncated boolean DEFAULT false NOT NULL,
    text_truncated_at integer,
    delivery_status text,
    delivery_detail text,
    delivery_checked_at timestamp with time zone,
    reconcile_required boolean DEFAULT false NOT NULL,
    provider_error_code text,
    ai_generated boolean DEFAULT false NOT NULL,
    sent_at timestamp with time zone NOT NULL,
    received_at timestamp with time zone DEFAULT now() NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    template_name text,
    client_request_id uuid,
    CONSTRAINT messages_channel_check CHECK ((channel = ANY (ARRAY['email'::text, 'whatsapp'::text]))),
    CONSTRAINT messages_delivery_status_check CHECK ((delivery_status = ANY (ARRAY['queued'::text, 'submitted'::text, 'accepted_by_provider'::text, 'delivered'::text, 'read'::text, 'bounced'::text, 'failed'::text, 'unknown'::text]))),
    CONSTRAINT messages_direction_check CHECK ((direction = ANY (ARRAY['inbound'::text, 'outbound'::text]))),
    CONSTRAINT messages_inbound_has_no_status CHECK (((direction <> 'inbound'::text) OR (delivery_status IS NULL))),
    CONSTRAINT messages_outbound_has_status CHECK (((direction <> 'outbound'::text) OR (delivery_status IS NOT NULL))),
    CONSTRAINT messages_text_truncated_at_check CHECK (((text_truncated_at IS NULL) OR (text_truncated_at >= 0)))
);

CREATE TABLE public.notifications (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    org_id uuid NOT NULL,
    user_id uuid NOT NULL,
    conversation_id uuid NOT NULL,
    notification_key text NOT NULL,
    title text NOT NULL,
    body text NOT NULL,
    read_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT notifications_body_check CHECK (((char_length(TRIM(BOTH FROM body)) >= 1) AND (char_length(TRIM(BOTH FROM body)) <= 1000))),
    CONSTRAINT notifications_title_check CHECK (((char_length(TRIM(BOTH FROM title)) >= 1) AND (char_length(TRIM(BOTH FROM title)) <= 160)))
);

CREATE TABLE public.organization_memberships (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    org_id uuid NOT NULL,
    user_id uuid NOT NULL,
    role text DEFAULT 'agent'::text NOT NULL,
    status text DEFAULT 'active'::text NOT NULL,
    invited_by uuid,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT organization_memberships_role_check CHECK ((role = ANY (ARRAY['owner'::text, 'admin'::text, 'agent'::text]))),
    CONSTRAINT organization_memberships_status_check CHECK ((status = ANY (ARRAY['invited'::text, 'active'::text, 'revoked'::text])))
);

CREATE TABLE public.organizations (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    name text NOT NULL,
    slug text NOT NULL,
    timezone text DEFAULT 'UTC'::text NOT NULL,
    status text DEFAULT 'draft'::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT organizations_name_check CHECK (((char_length(name) >= 1) AND (char_length(name) <= 200))),
    CONSTRAINT organizations_slug_check CHECK ((slug ~ '^[a-z0-9][a-z0-9-]{1,58}[a-z0-9]$'::text)),
    CONSTRAINT organizations_status_check CHECK ((status = ANY (ARRAY['draft'::text, 'active'::text, 'suspended'::text, 'archived'::text])))
);

CREATE TABLE public.provider_events (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    org_id uuid NOT NULL,
    account_id uuid,
    provider text NOT NULL,
    delivery_id text NOT NULL,
    event_type text NOT NULL,
    payload jsonb DEFAULT '{}'::jsonb NOT NULL,
    signature_verified boolean DEFAULT false NOT NULL,
    status text DEFAULT 'received'::text NOT NULL,
    attempts integer DEFAULT 0 NOT NULL,
    last_error text,
    received_at timestamp with time zone DEFAULT now() NOT NULL,
    processed_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT provider_events_status_check CHECK ((status = ANY (ARRAY['received'::text, 'processing'::text, 'processed'::text, 'failed'::text, 'ignored'::text])))
);

CREATE TABLE public.provider_sync_state (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    account_id uuid NOT NULL,
    org_id uuid NOT NULL,
    sync_scope text NOT NULL,
    last_sync_started_at timestamp with time zone,
    last_success_at timestamp with time zone,
    last_attempt_at timestamp with time zone,
    consecutive_failures integer DEFAULT 0 NOT NULL,
    status text DEFAULT 'unknown'::text NOT NULL,
    detail text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    cursor_value text DEFAULT ''::text NOT NULL,
    CONSTRAINT provider_sync_state_status_check CHECK ((status = ANY (ARRAY['unknown'::text, 'healthy'::text, 'degraded'::text, 'error'::text, 'reauthorized'::text])))
);

CREATE TABLE public.saved_views (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    org_id uuid NOT NULL,
    scope text NOT NULL,
    name text NOT NULL,
    visibility text NOT NULL,
    owner_user_id uuid,
    created_by uuid,
    filters jsonb NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT saved_views_filters_check CHECK ((jsonb_typeof(filters) = 'object'::text)),
    CONSTRAINT saved_views_name_check CHECK (((char_length(TRIM(BOTH FROM name)) >= 1) AND (char_length(TRIM(BOTH FROM name)) <= 100))),
    CONSTRAINT saved_views_scope_check CHECK ((scope = ANY (ARRAY['inbox'::text, 'pipeline'::text, 'contacts'::text]))),
    CONSTRAINT saved_views_visibility_check CHECK ((visibility = ANY (ARRAY['personal'::text, 'shared'::text]))),
    CONSTRAINT saved_views_visibility_owner_check CHECK ((((visibility = 'personal'::text) AND (owner_user_id IS NOT NULL)) OR ((visibility = 'shared'::text) AND (owner_user_id IS NULL))))
);

CREATE TABLE public.transactional_email_events (
    sns_message_id text NOT NULL,
    event_type text NOT NULL,
    received_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT transactional_email_events_event_type_check CHECK ((event_type = ANY (ARRAY['bounce'::text, 'complaint'::text])))
);

CREATE TABLE public.transactional_email_outbox (
    id uuid NOT NULL,
    idempotency_key text NOT NULL,
    recipient text NOT NULL,
    template text NOT NULL,
    payload_ciphertext text NOT NULL,
    payload_hash bytea NOT NULL,
    status text DEFAULT 'pending'::text NOT NULL,
    attempts integer DEFAULT 0 NOT NULL,
    next_attempt_at timestamp with time zone DEFAULT now() NOT NULL,
    lease_until timestamp with time zone,
    lease_token uuid,
    provider_message_id text,
    last_error text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    sent_at timestamp with time zone,
    CONSTRAINT transactional_email_lease_check CHECK (((status = 'processing'::text) = ((lease_until IS NOT NULL) AND (lease_token IS NOT NULL)))),
    CONSTRAINT transactional_email_outbox_attempts_check CHECK ((attempts >= 0)),
    CONSTRAINT transactional_email_outbox_status_check CHECK ((status = ANY (ARRAY['pending'::text, 'processing'::text, 'sent'::text, 'dead'::text]))),
    CONSTRAINT transactional_email_sent_check CHECK (((status = 'sent'::text) = (sent_at IS NOT NULL)))
);

CREATE TABLE public.transactional_email_suppressions (
    recipient text NOT NULL,
    reason text NOT NULL,
    sns_message_id text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT transactional_email_suppressions_reason_check CHECK ((reason = ANY (ARRAY['bounce'::text, 'complaint'::text])))
);

CREATE TABLE public.users (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    email public.citext NOT NULL,
    display_name text DEFAULT ''::text NOT NULL,
    auth_subject text,
    status text DEFAULT 'active'::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT users_status_check CHECK ((status = ANY (ARRAY['active'::text, 'disabled'::text])))
);

CREATE TABLE public.workflow_runs (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    org_id uuid NOT NULL,
    workflow_id uuid NOT NULL,
    workflow_version_id uuid NOT NULL,
    source_message_id uuid,
    conversation_id uuid,
    mode text NOT NULL,
    status text NOT NULL,
    definition_snapshot jsonb NOT NULL,
    input_snapshot jsonb NOT NULL,
    trace jsonb DEFAULT '{}'::jsonb NOT NULL,
    error_detail text,
    started_at timestamp with time zone DEFAULT now() NOT NULL,
    finished_at timestamp with time zone DEFAULT now() NOT NULL,
    retry_of_run_id uuid,
    retried_by_user_id uuid,
    CONSTRAINT workflow_runs_definition_snapshot_check CHECK ((jsonb_typeof(definition_snapshot) = 'object'::text)),
    CONSTRAINT workflow_runs_input_snapshot_check CHECK ((jsonb_typeof(input_snapshot) = 'object'::text)),
    CONSTRAINT workflow_runs_mode_check CHECK ((mode = ANY (ARRAY['test'::text, 'live'::text, 'retry'::text]))),
    CONSTRAINT workflow_runs_retry_metadata_check CHECK ((((mode = 'retry'::text) AND (retry_of_run_id IS NOT NULL)) OR ((mode <> 'retry'::text) AND (retry_of_run_id IS NULL)))),
    CONSTRAINT workflow_runs_status_check CHECK ((status = ANY (ARRAY['skipped'::text, 'completed'::text, 'failed'::text, 'running'::text]))),
    CONSTRAINT workflow_runs_trace_check CHECK ((jsonb_typeof(trace) = 'object'::text))
);

CREATE TABLE public.workflow_versions (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    org_id uuid NOT NULL,
    workflow_id uuid NOT NULL,
    version integer NOT NULL,
    definition_schema text DEFAULT 'inbound.v1'::text NOT NULL,
    definition jsonb NOT NULL,
    checksum text NOT NULL,
    status text DEFAULT 'draft'::text NOT NULL,
    created_by uuid,
    published_by uuid,
    published_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT workflow_versions_checksum_check CHECK ((checksum ~ '^[a-f0-9]{64}$'::text)),
    CONSTRAINT workflow_versions_definition_check CHECK ((jsonb_typeof(definition) = 'object'::text)),
    CONSTRAINT workflow_versions_definition_schema_check CHECK ((definition_schema = 'inbound.v1'::text)),
    CONSTRAINT workflow_versions_publish_check CHECK (((status = ANY (ARRAY['published'::text, 'retired'::text])) = ((published_by IS NOT NULL) AND (published_at IS NOT NULL)))),
    CONSTRAINT workflow_versions_status_check CHECK ((status = ANY (ARRAY['draft'::text, 'published'::text, 'retired'::text]))),
    CONSTRAINT workflow_versions_version_check CHECK ((version > 0))
);

CREATE TABLE public.workflows (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    org_id uuid NOT NULL,
    name text NOT NULL,
    description text DEFAULT ''::text NOT NULL,
    status text DEFAULT 'draft'::text NOT NULL,
    current_version_id uuid,
    created_by uuid,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    active_since timestamp with time zone,
    CONSTRAINT workflows_active_version_check CHECK (((status <> ALL (ARRAY['active'::text, 'paused'::text])) OR (current_version_id IS NOT NULL))),
    CONSTRAINT workflows_description_check CHECK ((char_length(description) <= 2000)),
    CONSTRAINT workflows_name_check CHECK (((char_length(TRIM(BOTH FROM name)) >= 1) AND (char_length(TRIM(BOTH FROM name)) <= 140))),
    CONSTRAINT workflows_status_check CHECK ((status = ANY (ARRAY['draft'::text, 'active'::text, 'paused'::text, 'archived'::text])))
);

CREATE TABLE public.workspace_invitations (
    id uuid NOT NULL,
    org_id uuid NOT NULL,
    role text NOT NULL,
    note text DEFAULT ''::text NOT NULL,
    token_hash text NOT NULL,
    created_by uuid NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    expires_at timestamp with time zone NOT NULL,
    accepted_by uuid,
    accepted_at timestamp with time zone,
    revoked_at timestamp with time zone,
    CONSTRAINT workspace_invitations_accepted_check CHECK (((accepted_by IS NULL) = (accepted_at IS NULL))),
    CONSTRAINT workspace_invitations_expiry_check CHECK ((expires_at > created_at)),
    CONSTRAINT workspace_invitations_note_check CHECK ((char_length(note) <= 200)),
    CONSTRAINT workspace_invitations_role_check CHECK ((role = ANY (ARRAY['owner'::text, 'admin'::text, 'agent'::text]))),
    CONSTRAINT workspace_invitations_single_outcome_check CHECK (((accepted_at IS NULL) OR (revoked_at IS NULL))),
    CONSTRAINT workspace_invitations_token_hash_check CHECK ((token_hash ~ '^[0-9a-f]{64}$'::text))
);
