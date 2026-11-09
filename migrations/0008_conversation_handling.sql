-- Handling policies own the response decision. Agents contain only the
-- reusable AI configuration referenced by a policy.
CREATE TABLE public.agents (
    id uuid DEFAULT gen_random_uuid() NOT NULL PRIMARY KEY,
    org_id uuid NOT NULL REFERENCES public.organizations(id) ON DELETE CASCADE,
    name text NOT NULL,
    instructions text DEFAULT ''::text NOT NULL,
    safety_rules text DEFAULT ''::text NOT NULL,
    updated_by uuid REFERENCES public.users(id) ON DELETE SET NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT agents_org_id_id_key UNIQUE (org_id, id),
    CONSTRAINT agents_org_name_key UNIQUE (org_id, name),
    CONSTRAINT agents_name_check CHECK (length(btrim(name)) BETWEEN 1 AND 120),
    CONSTRAINT agents_instructions_check CHECK (char_length(instructions) <= 4000),
    CONSTRAINT agents_safety_rules_check CHECK (char_length(safety_rules) <= 4000)
);

CREATE INDEX agents_org_updated_idx ON public.agents (org_id, updated_at DESC, id);
CREATE TRIGGER agents_set_updated_at
    BEFORE UPDATE ON public.agents
    FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();

CREATE TABLE public.handling_policies (
    id uuid DEFAULT gen_random_uuid() NOT NULL PRIMARY KEY,
    org_id uuid NOT NULL REFERENCES public.organizations(id) ON DELETE CASCADE,
    name text NOT NULL,
    response_mode text DEFAULT 'human'::text NOT NULL,
    handoff_message text DEFAULT 'I’m checking with our team and will get back to you.'::text NOT NULL,
    agent_id uuid,
    updated_by uuid REFERENCES public.users(id) ON DELETE SET NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT handling_policies_org_id_id_key UNIQUE (org_id, id),
    CONSTRAINT handling_policies_org_name_key UNIQUE (org_id, name),
    CONSTRAINT handling_policies_agent_org_fkey FOREIGN KEY (org_id, agent_id)
        REFERENCES public.agents(org_id, id) ON DELETE NO ACTION,
    CONSTRAINT handling_policies_name_check CHECK (length(btrim(name)) BETWEEN 1 AND 120),
    CONSTRAINT handling_policies_handoff_message_check CHECK (length(btrim(handoff_message)) BETWEEN 1 AND 500),
    CONSTRAINT handling_policies_response_mode_check CHECK (response_mode = ANY (ARRAY['human'::text, 'draft_only'::text, 'safe_auto'::text]))
);

CREATE INDEX handling_policies_org_updated_idx ON public.handling_policies (org_id, updated_at DESC, id);
CREATE INDEX handling_policies_agent_idx ON public.handling_policies (org_id, agent_id) WHERE agent_id IS NOT NULL;
CREATE TRIGGER handling_policies_set_updated_at
    BEFORE UPDATE ON public.handling_policies
    FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();

CREATE TABLE public.channel_policy_assignments (
    org_id uuid NOT NULL,
    channel_account_id uuid NOT NULL,
    handling_policy_id uuid NOT NULL,
    is_default boolean DEFAULT false NOT NULL,
    assigned_by uuid REFERENCES public.users(id) ON DELETE SET NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT channel_policy_assignments_pkey PRIMARY KEY (channel_account_id, handling_policy_id),
    CONSTRAINT channel_policy_assignments_channel_org_fkey FOREIGN KEY (channel_account_id, org_id)
        REFERENCES public.channel_accounts(id, org_id) ON DELETE CASCADE,
    CONSTRAINT channel_policy_assignments_policy_org_fkey FOREIGN KEY (org_id, handling_policy_id)
        REFERENCES public.handling_policies(org_id, id) ON DELETE CASCADE
);

CREATE UNIQUE INDEX channel_policy_assignments_default_idx
    ON public.channel_policy_assignments (channel_account_id) WHERE is_default;
CREATE INDEX channel_policy_assignments_policy_idx
    ON public.channel_policy_assignments (org_id, handling_policy_id, channel_account_id);

-- Convert the single old setting per organization/channel into one reusable
-- policy and one reusable AI Agent. Channels without an old setting receive
-- their own human-only policy so changing it cannot alter future channels.
INSERT INTO public.agents(org_id, name, instructions, updated_by)
SELECT p.org_id, initcap(p.channel) || ' Agent', p.instructions, p.updated_by
FROM public.assistant_channel_policies p;

INSERT INTO public.handling_policies(org_id, name, response_mode, handoff_message, agent_id, updated_by)
SELECT p.org_id,
       initcap(p.channel) || ' handling',
       CASE p.reply_mode WHEN 'off' THEN 'human' ELSE p.reply_mode END,
       p.handoff_message,
       a.id,
       p.updated_by
FROM public.assistant_channel_policies p
JOIN public.agents a ON a.org_id = p.org_id AND a.name = initcap(p.channel) || ' Agent';

INSERT INTO public.handling_policies(org_id, name, response_mode)
SELECT ca.org_id, 'Human handling · ' || right(ca.id::text, 8), 'human'
FROM public.channel_accounts ca
LEFT JOIN public.handling_policies existing
  ON existing.org_id = ca.org_id AND existing.name = initcap(ca.channel) || ' handling'
WHERE existing.id IS NULL;

INSERT INTO public.channel_policy_assignments(org_id, channel_account_id, handling_policy_id, is_default)
SELECT ca.org_id, ca.id, COALESCE(p.id, fallback.id), true
FROM public.channel_accounts ca
LEFT JOIN public.handling_policies p
  ON p.org_id = ca.org_id AND p.name = initcap(ca.channel) || ' handling'
LEFT JOIN public.handling_policies fallback
  ON fallback.org_id = ca.org_id AND fallback.name = 'Human handling · ' || right(ca.id::text, 8);

CREATE FUNCTION public.assign_default_handling_policy() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
DECLARE
    default_policy_id uuid;
BEGIN
    INSERT INTO public.handling_policies(org_id, name, response_mode)
    VALUES (NEW.org_id, 'Human handling · ' || right(NEW.id::text, 8), 'human')
    RETURNING id INTO STRICT default_policy_id;

    INSERT INTO public.channel_policy_assignments(org_id, channel_account_id, handling_policy_id, is_default)
    VALUES (NEW.org_id, NEW.id, default_policy_id, true);
    RETURN NEW;
END;
$$;

CREATE TRIGGER channel_accounts_assign_default_handling_policy
    AFTER INSERT ON public.channel_accounts
    FOR EACH ROW EXECUTE FUNCTION public.assign_default_handling_policy();

DROP TABLE public.assistant_channel_policies;
