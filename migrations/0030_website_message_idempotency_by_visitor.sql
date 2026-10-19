-- Older website sessions predate durable visitor identities. Give those
-- conversations one identity so request replay remains stable across sessions.
INSERT INTO public.website_visitors(org_id,account_id,conversation_id,origin,resume_hash)
SELECT DISTINCT ON (session.conversation_id)
       session.org_id,session.account_id,session.conversation_id,session.origin,session.token_hash
FROM public.website_sessions session
WHERE session.visitor_id IS NULL
ORDER BY session.conversation_id,session.created_at,session.id
ON CONFLICT (resume_hash) DO NOTHING;

UPDATE public.website_sessions session
SET visitor_id=visitor.id
FROM public.website_visitors visitor
WHERE session.visitor_id IS NULL
  AND visitor.org_id=session.org_id
  AND visitor.account_id=session.account_id
  AND visitor.conversation_id=session.conversation_id;

ALTER TABLE public.website_message_requests ADD COLUMN visitor_id uuid;
UPDATE public.website_message_requests request
SET visitor_id=session.visitor_id
FROM public.website_sessions session
WHERE session.id=request.session_id;

DO $$ BEGIN
    IF EXISTS (
        SELECT 1 FROM public.website_message_requests
        GROUP BY visitor_id,client_request_id HAVING count(*)>1
    ) THEN
        RAISE EXCEPTION 'website message request IDs are duplicated across sessions for one visitor';
    END IF;
END $$;

ALTER TABLE public.website_message_requests
    ALTER COLUMN visitor_id SET NOT NULL,
    DROP CONSTRAINT website_message_requests_pkey,
    ADD CONSTRAINT website_message_requests_pkey PRIMARY KEY(visitor_id,client_request_id),
    ADD CONSTRAINT website_message_requests_visitor_context_fkey
        FOREIGN KEY(visitor_id,org_id,account_id,conversation_id)
        REFERENCES public.website_visitors(id,org_id,account_id,conversation_id) ON DELETE CASCADE;

CREATE INDEX website_message_requests_session_idx
    ON public.website_message_requests(session_id);
