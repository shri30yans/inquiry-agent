-- Access sessions expire independently from the visitor's durable request
-- ledger, so deleting an expired session must not erase message idempotency.
ALTER TABLE public.website_message_requests
    DROP CONSTRAINT website_message_requests_session_context_fkey,
    ALTER COLUMN session_id DROP NOT NULL,
    ADD CONSTRAINT website_message_requests_session_fkey
        FOREIGN KEY(session_id) REFERENCES public.website_sessions(id) ON DELETE SET NULL;
