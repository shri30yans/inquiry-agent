CREATE FUNCTION public.require_published_agent_for_policy() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.agent_id IS NOT NULL AND NOT EXISTS (
        SELECT 1 FROM public.agent_activations a
        WHERE a.org_id=NEW.org_id AND a.agent_id=NEW.agent_id
    ) THEN
        RAISE EXCEPTION 'handling policy Agent must have a published version'
            USING ERRCODE='23514', CONSTRAINT='handling_policy_agent_published';
    END IF;
    RETURN NEW;
END;
$$;

CREATE TRIGGER handling_policy_requires_published_agent
BEFORE INSERT OR UPDATE OF agent_id ON public.handling_policies
FOR EACH ROW EXECUTE FUNCTION public.require_published_agent_for_policy();
