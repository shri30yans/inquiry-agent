ALTER TABLE public.conversations
    ADD CONSTRAINT conversations_website_email_optin_email_check
    CHECK (visitor_email_optin_email IS NULL OR (
        visitor_email_optin_email = lower(btrim(visitor_email_optin_email))
        AND char_length(visitor_email_optin_email) BETWEEN 3 AND 320
        AND visitor_email_optin_email ~ '^[^[:space:]@]+@[^[:space:]@]+$'
    ));
