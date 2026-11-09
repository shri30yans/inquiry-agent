ALTER TABLE public.agent_versions
    ALTER COLUMN allowed_tools SET DEFAULT '["knowledge_search","contact_lookup","update_contact_field","create_or_update_lead","handoff_to_human"]'::jsonb;
