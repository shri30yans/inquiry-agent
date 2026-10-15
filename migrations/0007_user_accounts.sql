-- Authentication identifies a user. This mapping selects that user's account
-- independently of browser storage, URL parameters, or organization-name order.
-- The existing organization remains the tenant boundary for all inquiry data.
CREATE TABLE public.user_accounts (
    user_id uuid NOT NULL,
    org_id uuid NOT NULL,
    created_at timestamptz DEFAULT now() NOT NULL,
    CONSTRAINT user_accounts_pkey PRIMARY KEY (user_id),
    CONSTRAINT user_accounts_user_fkey FOREIGN KEY (user_id)
        REFERENCES public.users(id) ON DELETE CASCADE,
    CONSTRAINT user_accounts_membership_fkey FOREIGN KEY (org_id, user_id)
        REFERENCES public.organization_memberships(org_id, user_id) ON DELETE RESTRICT
);

CREATE INDEX user_accounts_org_user_idx ON public.user_accounts(org_id, user_id);

-- Only the authenticated Go API resolves account context. Browser/Auth roles
-- never query the mapping through Supabase's Data API.
ALTER TABLE public.user_accounts ENABLE ROW LEVEL SECURITY;
REVOKE ALL PRIVILEGES ON TABLE public.user_accounts FROM PUBLIC;
DO $$
DECLARE role_name text;
BEGIN
    FOREACH role_name IN ARRAY ARRAY['anon', 'authenticated'] LOOP
        IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = role_name) THEN
            EXECUTE format('REVOKE ALL PRIVILEGES ON TABLE public.user_accounts FROM %I', role_name);
        END IF;
    END LOOP;
END;
$$;
