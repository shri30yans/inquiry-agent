ALTER TABLE public.agents
    ADD COLUMN qualification_fields jsonb NOT NULL DEFAULT '[]'::jsonb;

ALTER TABLE public.agent_versions
    ADD COLUMN qualification_fields jsonb NOT NULL DEFAULT '[]'::jsonb;

ALTER TABLE public.agent_versions
    ALTER COLUMN allowed_tools SET DEFAULT '["knowledge_search","contact_lookup","update_contact_field","request_contact_fields","create_or_update_lead","handoff_to_human"]'::jsonb;

CREATE FUNCTION public.valid_agent_qualification_fields(fields jsonb) RETURNS boolean
LANGUAGE sql IMMUTABLE AS $$
    SELECT jsonb_typeof(fields) = 'array'
       AND NOT EXISTS (
           SELECT 1 FROM jsonb_array_elements(fields) item
           WHERE jsonb_typeof(item) <> 'object'
              OR NOT (item ?& ARRAY['key','label','type','required'])
              OR jsonb_typeof(item->'key') <> 'string'
              OR item->>'key' !~ '^[a-z][a-z0-9_]{0,63}$'
              OR jsonb_typeof(item->'label') <> 'string'
              OR char_length(btrim(item->>'label')) NOT BETWEEN 1 AND 100
              OR item->>'type' NOT IN ('text','email','phone','number','choice')
              OR jsonb_typeof(item->'required') <> 'boolean'
       )
       AND (SELECT count(*) FROM jsonb_array_elements(fields)) <= 20
       AND (SELECT count(DISTINCT item->>'key') FROM jsonb_array_elements(fields) item)
           = (SELECT count(*) FROM jsonb_array_elements(fields));
$$;

ALTER TABLE public.agents
    ADD CONSTRAINT agents_qualification_fields_valid
        CHECK (public.valid_agent_qualification_fields(qualification_fields));
ALTER TABLE public.agent_versions
    ADD CONSTRAINT agent_versions_qualification_fields_valid
        CHECK (public.valid_agent_qualification_fields(qualification_fields));

CREATE TABLE public.contact_field_values (
    org_id uuid NOT NULL,
    contact_id uuid NOT NULL,
    field_key text NOT NULL CHECK (field_key ~ '^[a-z][a-z0-9_]{0,63}$'),
    field_type text NOT NULL CHECK (field_type IN ('text','email','phone','number','choice')),
    value jsonb NOT NULL,
    provenance text NOT NULL CHECK (provenance = 'self-reported'),
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (org_id,contact_id,field_key),
    FOREIGN KEY (contact_id,org_id) REFERENCES public.customers(id,org_id),
    CHECK ((field_type='number' AND jsonb_typeof(value)='number') OR
           (field_type<>'number' AND jsonb_typeof(value)='string'))
);
CREATE INDEX contact_field_values_org_key_idx ON public.contact_field_values(org_id,field_key,contact_id);
