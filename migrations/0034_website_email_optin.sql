ALTER TABLE public.conversations
    ADD COLUMN visitor_email_optin_at timestamptz,
    ADD COLUMN visitor_email_optin_email text;

ALTER TABLE public.conversations
    ADD CONSTRAINT conversations_website_email_optin_check
    CHECK ((visitor_email_optin_at IS NULL AND visitor_email_optin_email IS NULL)
        OR (visitor_email_optin_at IS NOT NULL AND visitor_email_optin_email IS NOT NULL AND channel = 'website'));
