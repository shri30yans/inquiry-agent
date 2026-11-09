CREATE OR REPLACE FUNCTION public.inbound_requires_takeover(
    requested_org uuid,
    requested_conversation uuid,
    requested_message uuid
) RETURNS boolean
LANGUAGE sql
STABLE
AS $$
    SELECT EXISTS (
        SELECT 1
        FROM public.messages inbound
        JOIN public.conversations conversation
          ON conversation.id = inbound.conversation_id
         AND conversation.org_id = inbound.org_id
        WHERE inbound.id = requested_message
          AND inbound.org_id = requested_org
          AND inbound.conversation_id = requested_conversation
          AND inbound.direction = 'inbound'
          AND (
              conversation.human_takeover
              OR EXISTS (
                  SELECT 1
                  FROM public.conversation_activity_events event
                  WHERE event.org_id = inbound.org_id
                    AND event.conversation_id = inbound.conversation_id
                    AND event.kind = 'teammate_replied'
                    AND event.created_at > inbound.created_at
              )
          )
    );
$$;
