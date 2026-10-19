-- Website visitors have a long-lived, origin-scoped resume credential while
-- website_sessions remain short-lived access sessions.
CREATE TABLE public.website_visitors (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    org_id uuid NOT NULL,
    account_id uuid NOT NULL,
    conversation_id uuid NOT NULL,
    origin text NOT NULL,
    resume_hash bytea NOT NULL,
    previous_resume_hash bytea,
    previous_valid_until timestamptz,
    resume_generation bigint DEFAULT 1 NOT NULL,
    revoked_at timestamptz,
    created_at timestamptz DEFAULT now() NOT NULL,
    last_seen_at timestamptz DEFAULT now() NOT NULL,
    CONSTRAINT website_visitors_pkey PRIMARY KEY (id),
    CONSTRAINT website_visitors_resume_hash_key UNIQUE (resume_hash),
    CONSTRAINT website_visitors_resume_hash_shape CHECK (octet_length(resume_hash)=32),
    CONSTRAINT website_visitors_previous_resume_hash_shape CHECK (previous_resume_hash IS NULL OR octet_length(previous_resume_hash)=32),
    CONSTRAINT website_visitors_origin_not_blank CHECK (btrim(origin)<>''),
    CONSTRAINT website_visitors_identity_key UNIQUE (id,org_id,account_id,conversation_id),
    CONSTRAINT website_visitors_account_org_fkey FOREIGN KEY(account_id,org_id) REFERENCES public.channel_accounts(id,org_id) ON DELETE CASCADE,
    CONSTRAINT website_visitors_conversation_account_org_fkey FOREIGN KEY(conversation_id,org_id,account_id) REFERENCES public.conversations(id,org_id,account_id) ON DELETE CASCADE
);
CREATE INDEX website_visitors_account_org_idx ON public.website_visitors(account_id,org_id,last_seen_at DESC);
CREATE UNIQUE INDEX website_visitors_previous_resume_hash_key ON public.website_visitors(previous_resume_hash) WHERE previous_resume_hash IS NOT NULL;

ALTER TABLE public.website_sessions ADD COLUMN visitor_id uuid;
ALTER TABLE public.website_sessions ADD CONSTRAINT website_sessions_visitor_context_fkey
    FOREIGN KEY(visitor_id,org_id,account_id,conversation_id)
    REFERENCES public.website_visitors(id,org_id,account_id,conversation_id) ON DELETE CASCADE;
CREATE INDEX website_sessions_visitor_idx ON public.website_sessions(visitor_id);

ALTER TABLE public.channel_accounts
    ADD COLUMN widget_last_seen_origin text,
    ADD COLUMN widget_last_seen_at timestamptz,
    ADD COLUMN widget_origin_rejections bigint DEFAULT 0 NOT NULL,
    ADD CONSTRAINT channel_accounts_widget_origin_rejections_check CHECK(widget_origin_rejections>=0);

CREATE TABLE public.website_identity_assertions (
    account_id uuid NOT NULL REFERENCES public.channel_accounts(id) ON DELETE CASCADE,
    nonce_hash bytea NOT NULL,
    used_at timestamptz DEFAULT now() NOT NULL,
    CONSTRAINT website_identity_assertions_pkey PRIMARY KEY(account_id,nonce_hash),
    CONSTRAINT website_identity_assertions_nonce_shape CHECK(octet_length(nonce_hash)=32)
);

ALTER TABLE public.customer_identities DROP CONSTRAINT customer_identities_verified_by_check,
    ADD CONSTRAINT customer_identities_verified_by_check CHECK(verified_by=ANY(ARRAY['system','user','provider','verified_by_site']));
ALTER TABLE public.website_visitors ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.website_identity_assertions ENABLE ROW LEVEL SECURITY;
REVOKE ALL PRIVILEGES ON TABLE public.website_visitors,public.website_identity_assertions FROM PUBLIC;
DO $$ DECLARE role_name text; BEGIN
 FOREACH role_name IN ARRAY ARRAY['anon','authenticated'] LOOP
  IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname=role_name) THEN
   EXECUTE format('REVOKE ALL PRIVILEGES ON TABLE public.website_visitors,public.website_identity_assertions FROM %I',role_name);
  END IF;
 END LOOP;
END $$;
