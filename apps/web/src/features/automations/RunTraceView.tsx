import { Badge } from "@/shared/ui/Badge";
import type { WorkflowRun } from "./api";
import { ConditionResults } from "./ConditionResults";
import { actionTraceLabels, actionTraceTones, actionTypeLabels, describeAction, type NameOf } from "./describe";
import { actionOutcome, branchSummary, findAction, readTrace } from "./runTrace";
import styles from "./RunTraceView.module.css";

/** What the run decided and what each action did. */
export function RunTraceView({ run, nameOf }: { run: WorkflowRun; nameOf: NameOf }) {
  const trace = readTrace(run);
  if (!trace) return <p className={styles.muted}>No evaluation was recorded for this run.</p>;
  const actions = trace.actions ?? [];
  const conditions = trace.conditions ?? [];
  return (
    <div className={styles.trace}>
      <p>{branchSummary(trace, run)}</p>
      {conditions.length ? <ConditionResults conditions={conditions} /> : null}
      {actions.length ? (
        <ol className={styles.actions}>
          {actions.map((entry) => {
            const action = findAction(run, entry.key);
            const outcome = actionOutcome(entry);
            return (
              <li key={entry.key} className={styles.action}>
                <Badge tone={actionTraceTones[entry.status]}>{actionTraceLabels[entry.status]}</Badge>
                <span>{action ? describeAction(action, nameOf) : actionTypeLabels[entry.type]}</span>
                {outcome ? <span className={styles.outcome}>{outcome}</span> : null}
              </li>
            );
          })}
        </ol>
      ) : null}
      {trace.transaction_rolled_back ? <p className={styles.warning}>Nothing from this attempt was kept: all of its changes were rolled back.</p> : null}
    </div>
  );
}
