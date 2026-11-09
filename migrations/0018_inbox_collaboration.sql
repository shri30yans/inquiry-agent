-- Inbox collaboration: priority, per-user reads, structured note mentions and activity.
ALTER TABLE public.conversations
    ADD COLUMN priority text NOT NULL DEFAULT 'normal'
        CHECK (priority IN ('low','normal','high','urgent'));

CREATE TABLE public.conversation_read_states (
    org_id uuid NOT NULL,
    conversation_id uuid NOT NULL,
    user_id uuid NOT NULL,
    last_read_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (org_id, conversation_id, user_id),
    FOREIGN KEY (conversation_id, org_id) REFERENCES public.conversations(id, org_id) ON DELETE CASCADE,
    FOREIGN KEY (org_id, user_id) REFERENCES public.organization_memberships(org_id, user_id) ON DELETE CASCADE
);

CREATE UNIQUE INDEX conversation_notes_id_org_key ON public.conversation_notes(id, org_id);
CREATE UNIQUE INDEX conversation_notes_identity_key ON public.conversation_notes(id, conversation_id, org_id);
CREATE TABLE public.conversation_note_mentions (
    org_id uuid NOT NULL,
    note_id uuid NOT NULL,
    conversation_id uuid NOT NULL,
    mentioned_user_id uuid NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (org_id, note_id, mentioned_user_id),
    FOREIGN KEY (note_id, conversation_id, org_id) REFERENCES public.conversation_notes(id, conversation_id, org_id) ON DELETE CASCADE,
    FOREIGN KEY (org_id, mentioned_user_id) REFERENCES public.organization_memberships(org_id, user_id) ON DELETE CASCADE
);
CREATE INDEX conversation_note_mentions_user_idx ON public.conversation_note_mentions(org_id, mentioned_user_id, created_at DESC);

CREATE TABLE public.conversation_activity_events (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id uuid NOT NULL,
    conversation_id uuid NOT NULL,
    actor_user_id uuid,
    kind text NOT NULL CHECK (kind IN ('priority_changed','reopened','teammate_replied','resolved')),
    details jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(details)='object'),
    created_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (conversation_id, org_id) REFERENCES public.conversations(id, org_id) ON DELETE CASCADE,
    FOREIGN KEY (org_id, actor_user_id) REFERENCES public.organization_memberships(org_id, user_id) ON DELETE SET NULL (actor_user_id)
);
CREATE INDEX conversation_activity_timeline_idx ON public.conversation_activity_events(org_id, conversation_id, created_at DESC, id DESC);
CREATE UNIQUE INDEX conversation_activity_reply_once_idx ON public.conversation_activity_events(org_id, conversation_id, (details->>'message_id')) WHERE kind='teammate_replied';

ALTER TABLE public.conversation_read_states ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.conversation_note_mentions ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.conversation_activity_events ENABLE ROW LEVEL SECURITY;
REVOKE ALL ON public.conversation_read_states, public.conversation_note_mentions, public.conversation_activity_events FROM PUBLIC;
DO $$ DECLARE role_name text; BEGIN
  FOREACH role_name IN ARRAY ARRAY['anon','authenticated'] LOOP
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname=role_name) THEN
      EXECUTE format('REVOKE ALL ON public.conversation_read_states, public.conversation_note_mentions, public.conversation_activity_events FROM %I', role_name);
    END IF;
  END LOOP;
END $$;
