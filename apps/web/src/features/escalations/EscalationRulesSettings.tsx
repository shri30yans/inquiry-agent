import { useState } from "react";
import { Plus, Siren } from "lucide-react";
import { canManage } from "@/features/session/api";
import { useWorkspace, useAccountPath } from "@/features/session/workspace";
import { Button } from "@/shared/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/shared/ui/card";
import { EmptyState } from "@/shared/ui/empty-state";
import { ErrorState } from "@/shared/ui/error-state";
import { LoadingState } from "@/shared/ui/loading-state";
import { useEscalationRules, type EscalationRule } from "./api";
import { DeleteRuleDialog } from "./DeleteRuleDialog";
import { EscalationRuleDialog } from "./EscalationRuleDialog";
import { EscalationRuleList } from "./EscalationRuleList";
import { RuleExplainer } from "./RuleExplainer";

export interface RulePolicyUsage {
  policies: { id: string; name: string }[];
  activeChannelCount: number;
}

export type RulePolicyUsageState =
  | { status: "loading" }
  | { status: "error"; retry: () => void }
  | { status: "ready"; byRuleId: Record<string, RulePolicyUsage> };

/** Settings section for phrase-based escalation rules. Owners and admins edit; everyone can read. */
export function EscalationRulesSettings({ usage }: { usage: RulePolicyUsageState }) {
  const { role } = useWorkspace();
  const path = useAccountPath();
  const manager = canManage(role);
  const rules = useEscalationRules();
  const [creating, setCreating] = useState(false);
  const [deleting, setDeleting] = useState<EscalationRule | null>(null);
  const openCreate = () => { setCreating(true); };

  return (
    <Card><CardHeader className="flex flex-wrap items-start justify-between gap-4"><div><CardTitle>Escalation rules</CardTitle><CardDescription>{manager ? "Create reusable phrase rules, then select them in response policies." : "Only owners and admins can add or delete rules."}</CardDescription></div>{manager ? <Button onClick={openCreate}><Plus size={15} aria-hidden />New rule</Button> : null}</CardHeader><CardContent className="grid gap-5">
      <RuleExplainer />
      {rules.isPending ? (
        <LoadingState label="Loading rules" />
      ) : rules.isError ? (
        <ErrorState error={rules.error} onRetry={() => { void rules.refetch(); }} />
      ) : rules.data.length === 0 ? (
        <EmptyState
          icon={<Siren size={20} aria-hidden />}
          title="No escalation rules yet"
          description="Add a phrase such as “refund” or “urgent” then enable the rule in the response policies that need it."
          action={manager ? <Button onClick={openCreate}>Add your first rule</Button> : undefined}
        />
      ) : (
        <div className="grid gap-3">
          <h3 className="text-sm font-semibold">Rules, in the order they are checked</h3>
          {usage.status === "error" ? <p role="alert" className="rounded-md border border-border p-3 text-sm text-muted-foreground">Activation status could not be confirmed. <button type="button" className="font-medium text-primary underline underline-offset-4" onClick={usage.retry}>Try again</button></p> : null}
          {usage.status === "loading" ? <p className="text-xs text-muted-foreground" role="status">Checking which policies and channels use these rules…</p> : null}
          <EscalationRuleList rules={rules.data} policyUsage={usage.status === "ready" ? usage.byRuleId : undefined} policyPath={(policyId) => path("assistant", "policies", policyId)} onDelete={manager ? setDeleting : undefined} />
        </div>
      )}
      {manager ? (
        <>
          <EscalationRuleDialog open={creating} onClose={() => { setCreating(false); }} />
          <DeleteRuleDialog rule={deleting} onClose={() => { setDeleting(null); }} />
        </>
      ) : null}
    </CardContent></Card>
  );
}
