-- Additive correctness boundaries. The existing baseline remains immutable.
-- Legacy rows may lack an intent hash; new command-owned sends always set it.
ALTER TABLE public.messages
    ADD COLUMN send_intent_hash bytea,
    ADD COLUMN source_draft_id uuid,
    ADD COLUMN source_message_id uuid,
    ADD CONSTRAINT messages_intent_hash_shape CHECK (send_intent_hash IS NULL OR octet_length(send_intent_hash)=32),
    ADD CONSTRAINT messages_draft_intent_required CHECK (source_draft_id IS NULL OR (direction='outbound' AND send_intent_hash IS NOT NULL)),
    ADD CONSTRAINT messages_source_is_outbound CHECK (source_message_id IS NULL OR direction='outbound'),
    ADD CONSTRAINT messages_identity_conversation_org_key UNIQUE (id,conversation_id,org_id);

ALTER TABLE public.drafts
    ADD COLUMN policy_snapshot jsonb NOT NULL DEFAULT '{}'::jsonb,
    ADD CONSTRAINT drafts_policy_snapshot_object CHECK (jsonb_typeof(policy_snapshot)='object'),
    ADD CONSTRAINT drafts_identity_conversation_org_key UNIQUE (id,conversation_id,org_id);

ALTER TABLE public.messages
    ADD CONSTRAINT messages_source_draft_context_fkey
        FOREIGN KEY (source_draft_id,conversation_id,org_id)
        REFERENCES public.drafts(id,conversation_id,org_id),
    ADD CONSTRAINT messages_source_message_context_fkey
        FOREIGN KEY (source_message_id,conversation_id,org_id)
        REFERENCES public.messages(id,conversation_id,org_id);

-- A definite pre-acceptance failure permits an explicit new approval/attempt.
-- Unknown, accepted, delivered and bounced outcomes retain the exclusive slot.
CREATE UNIQUE INDEX messages_one_active_intent_per_draft
    ON public.messages(org_id,source_draft_id)
    WHERE source_draft_id IS NOT NULL AND delivery_status<>'failed';
CREATE INDEX messages_source_message_context_idx
    ON public.messages(source_message_id,conversation_id,org_id)
    WHERE source_message_id IS NOT NULL;

ALTER TABLE public.assistant_draft_attempts
    ADD COLUMN claim_token uuid,
    ADD COLUMN lease_expires_at timestamptz,
    ADD CONSTRAINT assistant_generation_claim_pair CHECK ((claim_token IS NULL)=(lease_expires_at IS NULL));

-- A retry/finalizer may update delivery evidence, never change what was sent.
CREATE FUNCTION public.messages_protect_reserved_envelope() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF OLD.send_intent_hash IS NOT NULL AND
       ROW(NEW.org_id,NEW.conversation_id,NEW.account_id,NEW.direction,NEW.channel,
           NEW.from_addr,NEW.from_name,NEW.to_addrs,NEW.cc_addrs,NEW.subject,
           NEW.body_text,NEW.body_html,NEW.internet_message_id,NEW.in_reply_to,
           NEW.thread_references,NEW.headers,NEW.template_name,NEW.client_request_id,
           NEW.source_draft_id,NEW.source_message_id,NEW.send_intent_hash)
       IS DISTINCT FROM
       ROW(OLD.org_id,OLD.conversation_id,OLD.account_id,OLD.direction,OLD.channel,
           OLD.from_addr,OLD.from_name,OLD.to_addrs,OLD.cc_addrs,OLD.subject,
           OLD.body_text,OLD.body_html,OLD.internet_message_id,OLD.in_reply_to,
           OLD.thread_references,OLD.headers,OLD.template_name,OLD.client_request_id,
           OLD.source_draft_id,OLD.source_message_id,OLD.send_intent_hash)
    THEN
        RAISE EXCEPTION 'reserved send envelope is immutable' USING ERRCODE='23514';
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER messages_reserved_envelope_immutable
    BEFORE UPDATE ON public.messages FOR EACH ROW
    EXECUTE FUNCTION public.messages_protect_reserved_envelope();
REVOKE ALL ON FUNCTION public.messages_protect_reserved_envelope() FROM PUBLIC;

ALTER TABLE public.assistant_draft_attempts
    ADD CONSTRAINT assistant_attempts_source_org_fkey
    FOREIGN KEY (source_message_id,org_id) REFERENCES public.messages(id,org_id);

-- A batch being executed first is not proof that this message's rules finished.
-- Readiness is checked again at generation claim/save and automatic dispatch.
CREATE FUNCTION public.inbound_workflows_ready(source_id uuid, tenant_id uuid)
RETURNS boolean LANGUAGE sql STABLE AS $$
    SELECT EXISTS (
        SELECT 1 FROM public.messages m
        WHERE m.id=source_id AND m.org_id=tenant_id AND m.direction='inbound'
          AND NOT EXISTS (
            SELECT 1 FROM public.workflows w
            JOIN public.workflow_versions v
              ON v.id=w.current_version_id AND v.org_id=w.org_id
             AND v.workflow_id=w.id AND v.status='published'
            WHERE w.org_id=m.org_id AND w.status='active'
              AND m.received_at>=GREATEST(v.published_at,COALESCE(w.active_since,v.published_at))
              AND NOT EXISTS (
                SELECT 1 FROM public.workflow_runs r
                WHERE r.org_id=m.org_id AND r.workflow_id=w.id
                  AND r.source_message_id=m.id AND r.mode='live'
                  AND r.status IN ('completed','skipped')
              )
          )
    );
$$;
REVOKE ALL ON FUNCTION public.inbound_workflows_ready(uuid,uuid) FROM PUBLIC;
