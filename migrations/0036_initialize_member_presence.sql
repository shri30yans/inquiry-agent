INSERT INTO public.organization_member_presence (org_id, user_id)
SELECT org_id, user_id FROM public.organization_memberships
ON CONFLICT (org_id, user_id) DO NOTHING;

CREATE FUNCTION public.initialize_member_presence() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO public.organization_member_presence (org_id, user_id)
    VALUES (NEW.org_id, NEW.user_id)
    ON CONFLICT (org_id, user_id) DO NOTHING;
    RETURN NEW;
END;
$$;

CREATE TRIGGER organization_membership_presence_insert
AFTER INSERT ON public.organization_memberships
FOR EACH ROW EXECUTE FUNCTION public.initialize_member_presence();
