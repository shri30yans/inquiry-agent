-- Private staff collaboration has no path into messages or provider delivery.
CREATE TABLE public.conversation_notes (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id uuid NOT NULL,
    conversation_id uuid NOT NULL,
    author_user_id uuid NOT NULL,
    client_request_id uuid NOT NULL,
    body text NOT NULL CHECK (char_length(btrim(body)) BETWEEN 1 AND 5000),
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT conversation_notes_conversation_org_fkey
        FOREIGN KEY (conversation_id, org_id) REFERENCES public.conversations(id, org_id) ON DELETE CASCADE,
    CONSTRAINT conversation_notes_author_org_fkey
        FOREIGN KEY (org_id, author_user_id) REFERENCES public.organization_memberships(org_id, user_id),
    CONSTRAINT conversation_notes_request_key UNIQUE (org_id, conversation_id, author_user_id, client_request_id)
);
CREATE INDEX conversation_notes_timeline_idx
    ON public.conversation_notes (org_id, conversation_id, created_at DESC, id DESC);
CREATE INDEX conversation_notes_conversation_org_idx
    ON public.conversation_notes (conversation_id, org_id);
CREATE INDEX conversation_notes_author_org_idx
    ON public.conversation_notes (org_id, author_user_id);

-- Notes are append-only. Retention deletion remains possible for administrators.
CREATE FUNCTION public.reject_conversation_note_update() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'conversation notes are immutable' USING ERRCODE = '23514';
END;
$$;
CREATE TRIGGER conversation_notes_immutable BEFORE UPDATE ON public.conversation_notes
    FOR EACH ROW EXECUTE FUNCTION public.reject_conversation_note_update();
ALTER TABLE public.conversation_notes ENABLE ROW LEVEL SECURITY;
REVOKE ALL ON public.conversation_notes FROM PUBLIC;
REVOKE ALL ON FUNCTION public.reject_conversation_note_update() FROM PUBLIC;
-- Match the API-only access boundary even on databases with permissive defaults.
DO $$
DECLARE role_name text;
BEGIN
    FOREACH role_name IN ARRAY ARRAY['anon','authenticated'] LOOP
        IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname=role_name) THEN
            EXECUTE format('REVOKE ALL ON public.conversation_notes FROM %I', role_name);
        END IF;
    END LOOP;
END;
$$;
