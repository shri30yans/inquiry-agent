ALTER TABLE public.customers
    ADD COLUMN lifecycle_stage text NOT NULL DEFAULT 'lead'
        CHECK (lifecycle_stage IN ('lead','qualified','customer','churned'));

CREATE TABLE public.contact_custom_field_definitions (
    org_id uuid NOT NULL,
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    name text NOT NULL CHECK (char_length(btrim(name)) BETWEEN 1 AND 64),
    field_type text NOT NULL CHECK (field_type IN ('text','number','date','single_choice')),
    choices jsonb NOT NULL DEFAULT '[]'::jsonb CHECK (jsonb_typeof(choices)='array'),
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (org_id,id),
    UNIQUE (org_id,name),
    CHECK ((field_type='single_choice') OR choices='[]'::jsonb),
    CHECK ((field_type='single_choice') OR jsonb_array_length(choices)=0)
);

CREATE TABLE public.contact_lifecycle_events (
    org_id uuid NOT NULL,
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    contact_id uuid NOT NULL,
    previous_stage text CHECK (previous_stage IN ('lead','qualified','customer','churned')),
    new_stage text NOT NULL CHECK (new_stage IN ('lead','qualified','customer','churned')),
    actor_user_id uuid,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (org_id,id),
    FOREIGN KEY (contact_id,org_id) REFERENCES public.customers(id,org_id),
    FOREIGN KEY (org_id,actor_user_id) REFERENCES public.organization_memberships(org_id,user_id)
);
CREATE INDEX contact_lifecycle_events_timeline_idx ON public.contact_lifecycle_events(org_id,contact_id,created_at DESC,id DESC);

CREATE FUNCTION public.reject_contact_lifecycle_event_update() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'contact lifecycle history is immutable' USING ERRCODE='23514'; END;
$$;
CREATE TRIGGER contact_lifecycle_events_immutable BEFORE UPDATE OR DELETE ON public.contact_lifecycle_events
    FOR EACH ROW EXECUTE FUNCTION public.reject_contact_lifecycle_event_update();
INSERT INTO public.contact_lifecycle_events(org_id,contact_id,previous_stage,new_stage)
    SELECT org_id,id,NULL,'lead' FROM public.customers;

CREATE TABLE public.contact_imports (
    org_id uuid NOT NULL REFERENCES public.organizations(id),
    import_id uuid NOT NULL,
    content_hash bytea NOT NULL CHECK (octet_length(content_hash)=32),
    result jsonb NOT NULL CHECK (jsonb_typeof(result)='object'),
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (org_id,import_id)
);

CREATE TABLE public.contact_merges (
    org_id uuid NOT NULL,
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    source_contact_id uuid NOT NULL,
    target_contact_id uuid NOT NULL,
    actor_user_id uuid NOT NULL,
    reason text NOT NULL CHECK (char_length(btrim(reason)) BETWEEN 1 AND 1000),
    moved_identity_ids uuid[] NOT NULL DEFAULT ARRAY[]::uuid[],
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (org_id,id),
    UNIQUE (org_id,source_contact_id),
    CHECK (source_contact_id<>target_contact_id),
    CHECK (array_position(moved_identity_ids,NULL) IS NULL),
    FOREIGN KEY (source_contact_id,org_id) REFERENCES public.customers(id,org_id),
    FOREIGN KEY (target_contact_id,org_id) REFERENCES public.customers(id,org_id),
    FOREIGN KEY (org_id,actor_user_id) REFERENCES public.organization_memberships(org_id,user_id)
);
