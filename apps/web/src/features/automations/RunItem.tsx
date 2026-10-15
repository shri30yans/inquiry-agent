import { Link } from "react-router";
import { useWorkspacePath } from "@/features/session/workspace";
import { dateTime, relativeTime } from "@/shared/lib/format";
import { Badge } from "@/shared/ui/Badge";
import type { WorkflowRun } from "./api";
import { channelLabels, runModeLabels, runStatusLabels, runStatusTones, type NameOf } from "./describe";
import { RetryRunButton } from "./RetryRunButton";
import { RunTraceView } from "./RunTraceView";
import styles from "./RunItem.module.css";

interface RunItemProps {
  workflowId: string;
  run: WorkflowRun;
  canRetry: boolean;
  nameOf: NameOf;
}

export function RunItem({ workflowId, run, canRetry, nameOf }: RunItemProps) {
  const path = useWorkspacePath();
  const channel = run.input.channel === "email" || run.input.channel === "whatsapp" || run.input.channel === "website" ? channelLabels[run.input.channel] : run.input.channel;
  return (
    <li className={styles.run}>
      <div className={styles.header}>
        <Badge tone={runStatusTones[run.status]}>{runStatusLabels[run.status]}</Badge>
        <span className={styles.mode}>{runModeLabels[run.mode]}</span>
        <time className={styles.time} dateTime={run.started_at} title={dateTime(run.started_at)}>
          {relativeTime(run.started_at)}
        </time>
      </div>
      {run.mode === "retry" ? <p className={styles.meta}>Retry of an earlier failed attempt{run.retried_by ? `, started by ${run.retried_by}` : ""}.</p> : null}
      {run.error ? <p className={styles.error}>{run.error}</p> : null}
      <div className={styles.links}>
        {run.conversation_id ? <Link to={path("inbox", run.conversation_id)}>Open conversation</Link> : null}
        {canRetry && run.can_retry ? <RetryRunButton workflowId={workflowId} run={run} /> : null}
      </div>
      <details className={styles.details}>
        <summary>Details</summary>
        <dl className={styles.input}>
          <dt>Channel</dt>
          <dd>{channel}</dd>
          {run.input.subject ? (
            <>
              <dt>Subject</dt>
              <dd>{run.input.subject}</dd>
            </>
          ) : null}
          <dt>Message</dt>
          <dd className={styles.body}>{run.input.body || "(empty)"}</dd>
        </dl>
        <RunTraceView run={run} nameOf={nameOf} />
      </details>
    </li>
  );
}
