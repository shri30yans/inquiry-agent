import { Link } from "react-router";
import { CheckCircle2, Circle } from "lucide-react";
import { canManage } from "@/features/session/api";
import { useWorkspace, useWorkspacePath } from "@/features/session/workspace";
import { Panel } from "@/shared/ui/Page";
import { ErrorState } from "@/shared/ui/States";
import type { SetupStep } from "./home";
import { useSetupSteps } from "./useSetupSteps";
import styles from "./SetupChecklist.module.css";

/**
 * First-run guide. Steps still to do lead; finished ones collapse to one line
 * so the rest of Home stays in view. Disappears once every step is done and
 * never blocks Home while loading.
 */
export function SetupChecklist() {
  const setup = useSetupSteps();
  const { role } = useWorkspace();

  if (setup.status === "pending") return null;
  if (setup.status === "error") {
    return (
      <Panel title="Finish setting up">
        <ErrorState error={setup.error} onRetry={setup.retry} />
      </Panel>
    );
  }
  const remaining = setup.steps.filter((step) => !step.done);
  const completed = setup.steps.filter((step) => step.done);
  const done = completed.length;
  if (remaining.length === 0) return null;

  return (
    <Panel
      title="Finish setting up"
      description={`${done} of ${setup.steps.length} done.${canManage(role) ? "" : " An owner or admin completes most of these steps."}`}
    >
      <ol className={styles.steps}>
        {remaining.map((step) => (
          <SetupStepRow key={step.id} step={step} />
        ))}
      </ol>
      {completed.length ? (
        <p className={styles.completed}>
          <CheckCircle2 size={16} className={styles.doneIcon} aria-hidden />
          <span>
            <span className="visually-hidden">Already done: </span>
            {completed.map((step) => step.label).join(" · ")}
          </span>
        </p>
      ) : null}
    </Panel>
  );
}

function SetupStepRow({ step }: { step: SetupStep }) {
  const path = useWorkspacePath();
  return (
    <li className={styles.step}>
      <Circle size={20} className={styles.todoIcon} role="img" aria-label="To do:" />
      <div className={styles.text}>
        <Link to={path(...step.to)} className={styles.link}>
          {step.label}
        </Link>
        <span>{step.detail}</span>
      </div>
    </li>
  );
}
