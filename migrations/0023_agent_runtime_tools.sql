ALTER TABLE public.agent_versions
    ADD COLUMN allowed_tools jsonb NOT NULL DEFAULT '[]'::jsonb
    CHECK (jsonb_typeof(allowed_tools) = 'array');
