-- Policy-owned exact answers and a single, safe account default. Forward-only.
ALTER TABLE public.handling_policies ADD COLUMN is_system_default boolean NOT NULL DEFAULT false;
ALTER TABLE public.handling_policies ADD CONSTRAINT handling_default_is_human
    CHECK (NOT is_system_default OR (response_mode='human' AND agent_id IS NULL));
CREATE UNIQUE INDEX handling_one_system_default ON public.handling_policies(org_id) WHERE is_system_default;

INSERT INTO public.handling_policies(org_id,name,response_mode,is_system_default)
SELECT id,'Human inbox (default)','human',true FROM public.organizations;

-- Only consolidate unchanged, generated policies. Preserve custom behavior and names.
UPDATE public.channel_policy_assignments assignment
SET handling_policy_id=defaults.id
FROM public.handling_policies old, public.handling_policies defaults
WHERE old.id=assignment.handling_policy_id AND defaults.org_id=old.org_id AND defaults.is_system_default
  AND old.name ~ '^Human handling · [0-9a-f]{8}$' AND old.response_mode='human' AND old.agent_id IS NULL
  AND old.handoff_message='I’m checking with our team and will get back to you.';
DELETE FROM public.handling_policies old
WHERE old.name ~ '^Human handling · [0-9a-f]{8}$' AND old.response_mode='human' AND old.agent_id IS NULL
  AND old.handoff_message='I’m checking with our team and will get back to you.'
  AND NOT EXISTS (SELECT 1 FROM public.channel_policy_assignments a WHERE a.handling_policy_id=old.id);

CREATE OR REPLACE FUNCTION public.assign_default_handling_policy() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE default_policy_id uuid;
BEGIN
    INSERT INTO public.handling_policies(org_id,name,response_mode,is_system_default)
    VALUES(NEW.org_id,'Human inbox (default)','human',true)
    ON CONFLICT (org_id) WHERE is_system_default DO UPDATE SET org_id=EXCLUDED.org_id
    RETURNING id INTO STRICT default_policy_id;
    INSERT INTO public.channel_policy_assignments(org_id,channel_account_id,handling_policy_id,is_default)
    VALUES(NEW.org_id,NEW.id,default_policy_id,true);
    RETURN NEW;
END;
$$;

-- Exactly one, including after direct SQL writes. Reassignment can clear/set in one transaction.
CREATE FUNCTION public.require_channel_default_policy() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE channel_id uuid;
BEGIN
    IF TG_TABLE_NAME='channel_accounts' THEN channel_id=NEW.id;
    ELSIF TG_OP='DELETE' THEN channel_id=OLD.channel_account_id;
    ELSE channel_id=NEW.channel_account_id;
    END IF;
    IF EXISTS(SELECT 1 FROM public.channel_accounts WHERE id=channel_id)
       AND (SELECT count(*) FROM public.channel_policy_assignments WHERE channel_account_id=channel_id AND is_default)<>1 THEN
        RAISE EXCEPTION 'channel must have exactly one default handling policy' USING ERRCODE='23514';
    END IF;
    IF TG_TABLE_NAME='channel_policy_assignments' THEN
    IF TG_OP='UPDATE' THEN
    IF OLD.channel_account_id<>NEW.channel_account_id
       AND EXISTS(SELECT 1 FROM public.channel_accounts WHERE id=OLD.channel_account_id)
       AND (SELECT count(*) FROM public.channel_policy_assignments WHERE channel_account_id=OLD.channel_account_id AND is_default)<>1 THEN
        RAISE EXCEPTION 'channel must have exactly one default handling policy' USING ERRCODE='23514';
    END IF;
    END IF;
    END IF;
    RETURN NULL;
END;
$$;
CREATE CONSTRAINT TRIGGER channel_requires_default_policy
AFTER INSERT OR UPDATE ON public.channel_accounts DEFERRABLE INITIALLY DEFERRED
FOR EACH ROW EXECUTE FUNCTION public.require_channel_default_policy();
CREATE CONSTRAINT TRIGGER assignment_preserves_default_policy
AFTER INSERT OR UPDATE OR DELETE ON public.channel_policy_assignments DEFERRABLE INITIALLY DEFERRED
FOR EACH ROW EXECUTE FUNCTION public.require_channel_default_policy();

CREATE FUNCTION public.normalize_known_phrase(value text) RETURNS text
LANGUAGE sql IMMUTABLE STRICT PARALLEL SAFE
RETURN lower(btrim(regexp_replace(value,'[[:space:]]+',' ','g')));

CREATE TABLE public.policy_known_answers (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id uuid NOT NULL,
    policy_id uuid NOT NULL,
    name text NOT NULL CHECK (char_length(btrim(name)) BETWEEN 1 AND 120),
    reply text NOT NULL CHECK (char_length(btrim(reply)) BETWEEN 1 AND 800),
    UNIQUE(org_id,policy_id,id),
    FOREIGN KEY(org_id,policy_id) REFERENCES public.handling_policies(org_id,id) ON DELETE CASCADE
);
CREATE INDEX policy_known_answers_policy_idx ON public.policy_known_answers(org_id,policy_id);
CREATE TABLE public.policy_known_answer_phrases (
    org_id uuid NOT NULL,
    policy_id uuid NOT NULL,
    answer_id uuid NOT NULL,
    phrase text NOT NULL CHECK (char_length(btrim(phrase)) BETWEEN 1 AND 300),
    normalized_phrase text GENERATED ALWAYS AS (public.normalize_known_phrase(phrase)) STORED,
    PRIMARY KEY(org_id,policy_id,normalized_phrase),
    FOREIGN KEY(org_id,policy_id,answer_id) REFERENCES public.policy_known_answers(org_id,policy_id,id) ON DELETE CASCADE
);
CREATE INDEX policy_known_answer_phrases_answer_idx ON public.policy_known_answer_phrases(org_id,policy_id,answer_id);

ALTER TABLE public.drafts DROP CONSTRAINT drafts_source_check;
ALTER TABLE public.drafts ADD CONSTRAINT drafts_source_check
CHECK (source IN ('agent','human','agent_edited_by_human','known_answer'));

-- This app's Go API owns access; public Supabase clients must not reach its tables.
ALTER TABLE public.agents ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.handling_policies ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.channel_policy_assignments ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.policy_known_answers ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.policy_known_answer_phrases ENABLE ROW LEVEL SECURITY;
REVOKE ALL ON TABLE public.agents,public.handling_policies,public.channel_policy_assignments,
    public.policy_known_answers,public.policy_known_answer_phrases FROM PUBLIC;
REVOKE ALL ON FUNCTION public.assign_default_handling_policy(),public.require_channel_default_policy(),public.normalize_known_phrase(text) FROM PUBLIC;
DO $$
DECLARE role_name text;
BEGIN
  FOREACH role_name IN ARRAY ARRAY['anon','authenticated'] LOOP
    IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname=role_name) THEN
      EXECUTE format('REVOKE ALL ON TABLE public.agents,public.handling_policies,public.channel_policy_assignments,public.policy_known_answers,public.policy_known_answer_phrases FROM %I',role_name);
      EXECUTE format('REVOKE ALL ON FUNCTION public.assign_default_handling_policy(),public.require_channel_default_policy(),public.normalize_known_phrase(text) FROM %I',role_name);
    END IF;
  END LOOP;
END;
$$;
