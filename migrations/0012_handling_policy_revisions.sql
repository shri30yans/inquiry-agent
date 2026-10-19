-- Detect stale shared-policy editors instead of silently replacing newer rules.
ALTER TABLE public.handling_policies ADD COLUMN revision bigint NOT NULL DEFAULT 1 CHECK(revision>0);
CREATE FUNCTION public.advance_handling_policy_revision() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    NEW.revision=OLD.revision+1;
    RETURN NEW;
END;
$$;
CREATE TRIGGER handling_policy_revision BEFORE UPDATE ON public.handling_policies
FOR EACH ROW EXECUTE FUNCTION public.advance_handling_policy_revision();
REVOKE ALL ON FUNCTION public.advance_handling_policy_revision() FROM PUBLIC;
