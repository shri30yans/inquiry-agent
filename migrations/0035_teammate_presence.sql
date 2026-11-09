CREATE TABLE public.organization_member_presence (
    org_id uuid NOT NULL,
    user_id uuid NOT NULL,
    last_seen_at timestamptz,
    status text NOT NULL DEFAULT 'away' CHECK (status IN ('available', 'away')),
    PRIMARY KEY (org_id, user_id),
    FOREIGN KEY (org_id, user_id)
        REFERENCES public.organization_memberships(org_id, user_id) ON DELETE CASCADE
);

ALTER TABLE public.organization_member_presence ENABLE ROW LEVEL SECURITY;
REVOKE ALL ON public.organization_member_presence FROM PUBLIC;
DO $$ DECLARE role_name text; BEGIN
  FOREACH role_name IN ARRAY ARRAY['anon', 'authenticated'] LOOP
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname=role_name) THEN
      EXECUTE format('REVOKE ALL ON public.organization_member_presence FROM %I', role_name);
    END IF;
  END LOOP;
END $$;
