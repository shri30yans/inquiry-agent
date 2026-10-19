-- Both shared configuration editors require compare-and-swap revisions.
ALTER TABLE public.agents ADD COLUMN revision bigint NOT NULL DEFAULT 1 CHECK(revision>0);
ALTER FUNCTION public.advance_handling_policy_revision() RENAME TO advance_configuration_revision;
CREATE TRIGGER agent_revision BEFORE UPDATE ON public.agents
FOR EACH ROW EXECUTE FUNCTION public.advance_configuration_revision();

-- Connecting a new channel must not modify the existing shared default policy.
CREATE OR REPLACE FUNCTION public.assign_default_handling_policy() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE default_policy_id uuid;
BEGIN
    INSERT INTO public.handling_policies(org_id,name,response_mode,is_system_default)
    VALUES(NEW.org_id,'Human inbox (default)','human',true)
    ON CONFLICT (org_id) WHERE is_system_default DO NOTHING
    RETURNING id INTO default_policy_id;
    IF default_policy_id IS NULL THEN
        SELECT id INTO STRICT default_policy_id FROM public.handling_policies
        WHERE org_id=NEW.org_id AND is_system_default;
    END IF;
    INSERT INTO public.channel_policy_assignments(org_id,channel_account_id,handling_policy_id,is_default)
    VALUES(NEW.org_id,NEW.id,default_policy_id,true);
    RETURN NEW;
END;
$$;
