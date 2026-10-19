UPDATE public.drafts SET status='stale',auto_reply_state='skipped'
WHERE source='agent' AND status='proposed' AND policy_snapshot->>'agent_version' IS NULL;

DROP TRIGGER handling_policy_requires_published_agent ON public.handling_policies;
CREATE TRIGGER handling_policy_requires_published_agent
BEFORE INSERT OR UPDATE OF org_id,agent_id ON public.handling_policies
FOR EACH ROW EXECUTE FUNCTION public.require_published_agent_for_policy();
