-- Escalation behavior is selected by the handling policy, never an implicit global rule.
ALTER TABLE public.escalation_rules ADD CONSTRAINT escalation_rules_org_id_id_key UNIQUE(org_id,id);
CREATE TABLE public.policy_escalation_rules (
    org_id uuid NOT NULL,
    policy_id uuid NOT NULL,
    rule_id uuid NOT NULL,
    PRIMARY KEY(org_id,policy_id,rule_id),
    FOREIGN KEY(org_id,policy_id) REFERENCES public.handling_policies(org_id,id) ON DELETE CASCADE,
    FOREIGN KEY(org_id,rule_id) REFERENCES public.escalation_rules(org_id,id) ON DELETE CASCADE
);
CREATE INDEX policy_escalation_rules_rule_idx ON public.policy_escalation_rules(org_id,rule_id,policy_id);
-- Existing rules previously applied everywhere. Preserve that behavior explicitly
-- for existing policies. New policies and rules require an explicit selection.
INSERT INTO public.policy_escalation_rules(org_id,policy_id,rule_id)
SELECT p.org_id,p.id,r.id FROM public.handling_policies p JOIN public.escalation_rules r ON r.org_id=p.org_id;
ALTER TABLE public.policy_escalation_rules ENABLE ROW LEVEL SECURITY;
REVOKE ALL ON public.policy_escalation_rules FROM PUBLIC;
DO $$
DECLARE role_name text;
BEGIN
  FOREACH role_name IN ARRAY ARRAY['anon','authenticated'] LOOP
    IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname=role_name) THEN
      EXECUTE format('REVOKE ALL ON TABLE public.policy_escalation_rules FROM %I',role_name);
    END IF;
  END LOOP;
END;
$$;
