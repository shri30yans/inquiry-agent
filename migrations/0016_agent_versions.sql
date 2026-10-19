-- Published agent snapshots are immutable. Activations are append-only, so
-- rollback is represented by a new activation of an older version.
CREATE TABLE public.agent_versions (
    org_id uuid NOT NULL,
    agent_id uuid NOT NULL,
    version bigint NOT NULL CHECK (version > 0),
    name text NOT NULL,
    instructions text NOT NULL,
    safety_rules text NOT NULL,
    knowledge_versions jsonb NOT NULL DEFAULT '[]'::jsonb CHECK (jsonb_typeof(knowledge_versions) = 'array'),
    authored_by uuid REFERENCES public.users(id) ON DELETE SET NULL,
    published_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (agent_id, version),
    UNIQUE (org_id, agent_id, version),
    FOREIGN KEY (org_id, agent_id) REFERENCES public.agents(org_id, id) ON DELETE CASCADE
);
CREATE INDEX agent_versions_org_agent_idx ON public.agent_versions(org_id, agent_id, version DESC);

CREATE TABLE public.agent_activations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id uuid NOT NULL,
    agent_id uuid NOT NULL,
    version bigint NOT NULL,
    activated_by uuid REFERENCES public.users(id) ON DELETE SET NULL,
    activated_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    FOREIGN KEY (org_id, agent_id, version) REFERENCES public.agent_versions(org_id, agent_id, version) ON DELETE CASCADE
);
CREATE INDEX agent_activations_active_idx ON public.agent_activations(org_id, agent_id, activated_at DESC, id DESC);

CREATE FUNCTION public.reject_agent_history_mutation() RETURNS trigger
LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'agent history is immutable'; END; $$;
CREATE TRIGGER agent_versions_immutable BEFORE UPDATE OR DELETE ON public.agent_versions
FOR EACH ROW EXECUTE FUNCTION public.reject_agent_history_mutation();
CREATE TRIGGER agent_activations_immutable BEFORE UPDATE OR DELETE ON public.agent_activations
FOR EACH ROW EXECUTE FUNCTION public.reject_agent_history_mutation();

-- Preserve the currently configured behavior as each existing Agent's first
-- published version when the additive migration is installed.
INSERT INTO public.agent_versions(org_id,agent_id,version,name,instructions,safety_rules,knowledge_versions,authored_by)
SELECT a.org_id,a.id,1,a.name,a.instructions,a.safety_rules,
       COALESCE((SELECT jsonb_agg(jsonb_build_object('id',k.id::text,'version',k.version) ORDER BY k.id)
                 FROM public.knowledge_items k WHERE k.org_id=a.org_id AND k.status='published' AND (k.expires_at IS NULL OR k.expires_at>now())), '[]'::jsonb),
       a.updated_by
FROM public.agents a;
INSERT INTO public.agent_activations(org_id,agent_id,version,activated_by)
SELECT org_id,agent_id,version,authored_by FROM public.agent_versions;

-- A new activation changes the authority behind every still-proposed Agent
-- reply. Mark those drafts stale atomically with the activation.
CREATE FUNCTION public.invalidate_agent_drafts_on_activation() RETURNS trigger
LANGUAGE plpgsql AS $$ BEGIN
    UPDATE public.drafts SET status='stale',auto_reply_state='skipped'
    WHERE org_id=NEW.org_id AND source='agent' AND status='proposed'
      AND policy_snapshot->>'agent_id'=NEW.agent_id::text;
    RETURN NEW;
END; $$;
CREATE TRIGGER agent_activation_invalidate_drafts AFTER INSERT ON public.agent_activations
FOR EACH ROW EXECUTE FUNCTION public.invalidate_agent_drafts_on_activation();
