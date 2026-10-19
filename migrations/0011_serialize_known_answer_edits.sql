-- Answer edits and send reservations take the same parent-policy lock, even
-- when a maintenance command writes a child row directly.
CREATE FUNCTION public.lock_known_answer_policy() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE tenant uuid; policy uuid;
BEGIN
    IF TG_OP='DELETE' THEN tenant=OLD.org_id; policy=OLD.policy_id;
    ELSE tenant=NEW.org_id; policy=NEW.policy_id;
    END IF;
    IF TG_OP='UPDATE' THEN
        IF OLD.org_id<>NEW.org_id OR OLD.policy_id<>NEW.policy_id THEN
            RAISE EXCEPTION 'known answers cannot move between policies' USING ERRCODE='23514';
        END IF;
    END IF;
    PERFORM 1 FROM public.handling_policies WHERE org_id=tenant AND id=policy FOR UPDATE;
    IF TG_OP='DELETE' THEN RETURN OLD; END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER known_answers_lock_policy BEFORE INSERT OR UPDATE OR DELETE ON public.policy_known_answers
FOR EACH ROW EXECUTE FUNCTION public.lock_known_answer_policy();
CREATE TRIGGER known_answer_phrases_lock_policy BEFORE INSERT OR UPDATE OR DELETE ON public.policy_known_answer_phrases
FOR EACH ROW EXECUTE FUNCTION public.lock_known_answer_policy();
REVOKE ALL ON FUNCTION public.lock_known_answer_policy() FROM PUBLIC;
