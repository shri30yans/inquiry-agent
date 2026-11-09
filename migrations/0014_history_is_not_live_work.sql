-- Mailbox history predating connection is context, never a new automation event.
-- received_at uses IMAP's server arrival timestamp, not its sender-controlled Date.
-- Conservatively classify pre-existing imported mail using its stored sent date.
UPDATE public.messages m SET received_at=LEAST(m.received_at,m.sent_at)
FROM public.channel_accounts a
WHERE m.account_id=a.id AND m.org_id=a.org_id AND m.channel='email'
  AND m.direction='inbound' AND m.sent_at<a.created_at;

CREATE FUNCTION public.is_live_inbound(source_id uuid,tenant_id uuid) RETURNS boolean
LANGUAGE sql STABLE AS $$
    SELECT EXISTS(SELECT 1 FROM public.messages m
        JOIN public.channel_accounts a ON a.id=m.account_id AND a.org_id=m.org_id
        WHERE m.id=source_id AND m.org_id=tenant_id AND m.direction='inbound'
          AND (m.channel<>'email' OR m.received_at>=a.created_at));
$$;
REVOKE ALL ON FUNCTION public.is_live_inbound(uuid,uuid) FROM PUBLIC;

CREATE OR REPLACE FUNCTION public.inbound_workflows_ready(source_id uuid, tenant_id uuid)
RETURNS boolean LANGUAGE sql STABLE AS $$
    SELECT EXISTS (
        SELECT 1 FROM public.messages m
        WHERE m.id=source_id AND m.org_id=tenant_id AND m.direction='inbound' AND public.is_live_inbound(m.id,m.org_id)
          AND NOT EXISTS (
            SELECT 1 FROM public.workflows w
            JOIN public.workflow_versions v
              ON v.id=w.current_version_id AND v.org_id=w.org_id
             AND v.workflow_id=w.id AND v.status='published'
            WHERE w.org_id=m.org_id AND w.status='active'
              AND m.received_at>=GREATEST(v.published_at,COALESCE(w.active_since,v.published_at))
              AND NOT EXISTS (
                SELECT 1 FROM public.workflow_runs r
                WHERE r.org_id=m.org_id AND r.workflow_id=w.id
                  AND r.source_message_id=m.id AND r.mode='live'
                  AND r.status IN ('completed','skipped')
              )
          )
    );
$$;
