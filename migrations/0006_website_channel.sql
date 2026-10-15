-- Public website visitor sessions use the existing conversation and message
-- model. The only browser credential persisted here is a SHA-256 token hash.
ALTER TABLE public.assistant_channel_policies
    DROP CONSTRAINT assistant_channel_policies_channel_check,
    ADD CONSTRAINT assistant_channel_policies_channel_check
        CHECK (channel = ANY (ARRAY['email'::text, 'whatsapp'::text, 'website'::text]));

ALTER TABLE public.channel_accounts
    DROP CONSTRAINT channel_accounts_channel_check,
    ADD CONSTRAINT channel_accounts_channel_check
        CHECK (channel = ANY (ARRAY['email'::text, 'whatsapp'::text, 'website'::text])),
    DROP CONSTRAINT channel_accounts_provider_channel_check,
    ADD CONSTRAINT channel_accounts_provider_channel_check
        CHECK (((channel = 'email'::text AND provider = 'imap_smtp'::text)
            OR (channel = 'whatsapp'::text AND provider = 'whatsapp_cloud'::text)
            OR (channel = 'website'::text AND provider = 'website_api'::text)));

ALTER TABLE public.conversations
    DROP CONSTRAINT conversations_channel_check,
    ADD CONSTRAINT conversations_channel_check
        CHECK (channel = ANY (ARRAY['email'::text, 'whatsapp'::text, 'website'::text]));

ALTER TABLE public.customer_identities
    DROP CONSTRAINT customer_identities_channel_check,
    ADD CONSTRAINT customer_identities_channel_check
        CHECK (channel = ANY (ARRAY['email'::text, 'whatsapp'::text, 'website'::text, 'manual'::text, 'import'::text]));

ALTER TABLE public.customers
    DROP CONSTRAINT customers_source_channel_check,
    ADD CONSTRAINT customers_source_channel_check
        CHECK (source_channel = ANY (ARRAY['email'::text, 'whatsapp'::text, 'website'::text, 'manual'::text, 'import'::text, 'workflow'::text]));

ALTER TABLE public.drafts
    DROP CONSTRAINT drafts_channel_check,
    ADD CONSTRAINT drafts_channel_check
        CHECK (channel = ANY (ARRAY['email'::text, 'whatsapp'::text, 'website'::text]));

ALTER TABLE public.messages
    DROP CONSTRAINT messages_channel_check,
    ADD CONSTRAINT messages_channel_check
        CHECK (channel = ANY (ARRAY['email'::text, 'whatsapp'::text, 'website'::text]));

-- Opaque website identities are a separate provider_id namespace, so claimed
-- emails or phone numbers are never linked to a customer's existing identity.
CREATE TABLE public.website_sessions (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    org_id uuid NOT NULL,
    account_id uuid NOT NULL,
    conversation_id uuid NOT NULL,
    token_hash bytea NOT NULL,
    origin text NOT NULL,
    expires_at timestamp with time zone NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT website_sessions_pkey PRIMARY KEY (id),
    CONSTRAINT website_sessions_token_hash_key UNIQUE (token_hash),
    CONSTRAINT website_sessions_token_hash_shape CHECK (octet_length(token_hash) = 32),
    CONSTRAINT website_sessions_origin_not_blank CHECK (btrim(origin) <> ''),
    CONSTRAINT website_sessions_identity_key UNIQUE (id, org_id, account_id, conversation_id),
    CONSTRAINT website_sessions_account_org_fkey
        FOREIGN KEY (account_id, org_id) REFERENCES public.channel_accounts(id, org_id) ON DELETE CASCADE,
    CONSTRAINT website_sessions_conversation_account_org_fkey
        FOREIGN KEY (conversation_id, org_id, account_id) REFERENCES public.conversations(id, org_id, account_id) ON DELETE CASCADE
);

CREATE INDEX website_sessions_account_org_idx
    ON public.website_sessions(account_id, org_id, expires_at);
CREATE INDEX website_sessions_conversation_org_idx
    ON public.website_sessions(conversation_id, org_id);
CREATE INDEX website_sessions_expires_at_idx
    ON public.website_sessions(expires_at);

-- This separate idempotency ledger scopes client request UUIDs to a visitor
-- session and stores the exact normalized body hash without consuming the
-- global outbound request-id namespace on messages.
CREATE TABLE public.website_message_requests (
    session_id uuid NOT NULL,
    client_request_id uuid NOT NULL,
    org_id uuid NOT NULL,
    account_id uuid NOT NULL,
    conversation_id uuid NOT NULL,
    payload_hash bytea NOT NULL,
    message_id uuid NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT website_message_requests_pkey PRIMARY KEY (session_id, client_request_id),
    CONSTRAINT website_message_requests_payload_hash_shape CHECK (octet_length(payload_hash) = 32),
    CONSTRAINT website_message_requests_session_context_fkey
        FOREIGN KEY (session_id, org_id, account_id, conversation_id)
        REFERENCES public.website_sessions(id, org_id, account_id, conversation_id) ON DELETE CASCADE,
    CONSTRAINT website_message_requests_message_context_fkey
        FOREIGN KEY (message_id, conversation_id, org_id)
        REFERENCES public.messages(id, conversation_id, org_id) ON DELETE CASCADE
);

CREATE INDEX website_message_requests_message_idx
    ON public.website_message_requests(message_id);
CREATE INDEX messages_website_visitor_page_idx
    ON public.messages(conversation_id, sent_at DESC, id DESC)
    WHERE channel = 'website';

-- The service API is the only public visitor boundary. Keep the session and
-- request tables inaccessible through PostgREST roles; no public grants are
-- introduced by this migration.
ALTER TABLE public.website_sessions ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.website_message_requests ENABLE ROW LEVEL SECURITY;
REVOKE ALL PRIVILEGES ON TABLE public.website_sessions FROM PUBLIC;
REVOKE ALL PRIVILEGES ON TABLE public.website_message_requests FROM PUBLIC;

DO $$
DECLARE
    role_name text;
BEGIN
    FOREACH role_name IN ARRAY ARRAY['anon', 'authenticated'] LOOP
        IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = role_name) THEN
            EXECUTE format('REVOKE ALL PRIVILEGES ON TABLE public.website_sessions FROM %I', role_name);
            EXECUTE format('REVOKE ALL PRIVILEGES ON TABLE public.website_message_requests FROM %I', role_name);
        END IF;
    END LOOP;
END;
$$;
