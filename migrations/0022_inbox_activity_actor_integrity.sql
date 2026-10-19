-- Keep automatic replies in history without treating them as teammate replies.
ALTER TABLE public.conversation_activity_events
    DROP CONSTRAINT conversation_activity_events_kind_check;

UPDATE public.conversation_activity_events
SET kind='automatic_reply'
WHERE kind='teammate_replied' AND actor_user_id IS NULL;

ALTER TABLE public.conversation_activity_events
    ADD CONSTRAINT conversation_activity_events_kind_check
        CHECK (kind IN ('priority_changed','reopened','teammate_replied','automatic_reply','resolved')),
    ADD CONSTRAINT conversation_activity_events_teammate_actor_check
        CHECK (kind <> 'teammate_replied' OR actor_user_id IS NOT NULL);
