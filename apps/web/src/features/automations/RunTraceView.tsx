import { Badge } from "@/shared/ui/badge";
import type { WorkflowRun } from "./api";
import { ConditionResults } from "./ConditionResults";
import { actionTraceLabels, actionTraceTones, actionTypeLabels, describeAction, type NameOf } from "./describe";
import { actionOutcome, branchSummary, findAction, readTrace } from "./runTrace";

/** What the run decided and what each action did. */
export function RunTraceView({ run, nameOf }: { run: WorkflowRun; nameOf: NameOf }) {
  const trace = readTrace(run);
  if (!trace) return <p className="text-sm text-muted-foreground">No evaluation was recorded for this run.</p>;
  const actions = trace.actions ?? [];
  const conditions = trace.conditions ?? [];
  return (
    <div className="mt-3 grid gap-3 border-t border-border pt-3">
      <p className="text-sm">{branchSummary(trace, run)}</p>
      {conditions.length ? <ConditionResults conditions={conditions} /> : null}
      {actions.length ? (
        <ol className="grid gap-2">
          {actions.map((entry) => {
            const action = findAction(run, entry.key);
            const outcome = actionOutcome(entry);
            return (
              <li key={entry.key} className="grid gap-2 rounded-md border border-border p-3 sm:grid-cols-[auto_1fr] sm:items-center">
                <Badge variant={actionTraceTones[entry.status]}>{actionTraceLabels[entry.status]}</Badge>
                <span>{action ? describeAction(action, nameOf) : actionTypeLabels[entry.type]}</span>
                {outcome ? <span className="text-xs text-muted-foreground sm:col-start-2">{outcome}</span> : null}
              </li>
            );
          })}
        </ol>
      ) : null}
      {trace.transaction_rolled_back ? <p role="status" className="text-sm text-muted-foreground">Nothing from this attempt was kept: all of its changes were rolled back.</p> : null}
    </div>
  );
}
