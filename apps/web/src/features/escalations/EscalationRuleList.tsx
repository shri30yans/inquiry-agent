import { Trash2 } from "lucide-react";
import { Link } from "react-router";
import { Badge } from "@/shared/ui/badge";
import { Button } from "@/shared/ui/button";
import type { EscalationRule } from "./api";
import { slaSummary } from "./ruleForm";

interface RulePolicyUsage {
  policies: { id: string; name: string }[];
  activeChannelCount: number;
}

interface EscalationRuleListProps {
  rules: EscalationRule[];
  policyUsage?: Record<string, RulePolicyUsage>;
  policyPath?: (policyId: string) => string;
  /** Present only for people who may delete rules. */
  onDelete?: (rule: EscalationRule) => void;
}

/** Rules in the order they are checked: highest priority first, then oldest. */
export function EscalationRuleList({ rules, policyUsage, policyPath, onDelete }: EscalationRuleListProps) {
  return (
    <ol className="grid gap-3">
      {rules.map((rule) => {
        const usage = policyUsage?.[rule.id];
        return <li key={rule.id} className="flex items-start justify-between gap-4 rounded-lg border border-border p-4">
          <div className="grid min-w-0 gap-2">
            <div className="flex flex-wrap items-center gap-2">
              <strong>{rule.name}</strong>
              {rule.enabled ? null : <Badge variant="outline">Disabled</Badge>}
            </div>
            <p className="text-sm">
              Message contains <q>{rule.match_text}</q>
            </p>
            <p className="flex flex-wrap gap-x-3 gap-y-1 text-xs text-muted-foreground">
              <span>Priority {rule.priority}</span>
              <span>{rule.assignee_user_id ? `Assigns to ${rule.assignee_name || "a teammate"}` : "Keeps current assignee"}</span>
              <span>{slaSummary(rule.sla_minutes)}</span>
            </p>
            {policyUsage ? <p className="text-xs text-muted-foreground">
              {!rule.enabled ? "Disabled for routing" : usage?.policies.length ? `Selected in ${usage.policies.length} ${usage.policies.length === 1 ? "policy" : "policies"} · active on ${usage.activeChannelCount} channels` : "Not selected in a response policy · not active on any channel"}
              {usage && usage.policies.length > 0 && policyPath ? <span> · {usage.policies.map((policy, index) => <span key={policy.id}>{index > 0 ? ", " : ""}<Link className="underline-offset-4 hover:underline" to={policyPath(policy.id)}>{policy.name}</Link></span>)}</span> : null}
            </p> : null}
          </div>
          {onDelete ? (
            <Button size="icon" variant="ghost" aria-label={`Delete rule ${rule.name}`} onClick={() => { onDelete(rule); }}><Trash2 size={16} aria-hidden /></Button>
          ) : null}
        </li>;
      })}
    </ol>
  );
}
