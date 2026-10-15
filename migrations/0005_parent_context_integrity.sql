-- Parent identity matters in addition to tenant identity.
ALTER TABLE public.workflow_versions
    ADD CONSTRAINT workflow_versions_identity_owner_org_key UNIQUE(id,workflow_id,org_id);
ALTER TABLE public.workflows
    ADD CONSTRAINT workflows_current_version_owner_fkey
    FOREIGN KEY(current_version_id,id,org_id)
    REFERENCES public.workflow_versions(id,workflow_id,org_id);
ALTER TABLE public.workflow_runs
    ADD CONSTRAINT workflow_runs_version_owner_fkey
    FOREIGN KEY(workflow_version_id,workflow_id,org_id)
    REFERENCES public.workflow_versions(id,workflow_id,org_id),
    ADD CONSTRAINT workflow_runs_source_context_fkey
    FOREIGN KEY(source_message_id,conversation_id,org_id)
    REFERENCES public.messages(id,conversation_id,org_id);
ALTER TABLE public.drafts
    ADD CONSTRAINT drafts_conversation_context_fkey
    FOREIGN KEY(conversation_id,org_id) REFERENCES public.conversations(id,org_id),
    ADD CONSTRAINT drafts_source_context_fkey
    FOREIGN KEY(source_message_id,conversation_id,org_id)
    REFERENCES public.messages(id,conversation_id,org_id),
    ADD CONSTRAINT drafts_sent_context_fkey
    FOREIGN KEY(sent_message_id,conversation_id,org_id)
    REFERENCES public.messages(id,conversation_id,org_id);
ALTER TABLE public.message_attachments
    ADD CONSTRAINT attachments_message_context_fkey
    FOREIGN KEY(message_id,conversation_id,org_id)
    REFERENCES public.messages(id,conversation_id,org_id);
