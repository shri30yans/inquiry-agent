import { Link } from "react-router";
import { useAccountPath } from "@/features/session/workspace";
import { dateTime, relativeTime } from "@/shared/lib/format";
import { Badge } from "@/shared/ui/badge";
import type { WorkflowRun } from "./api";
import { channelLabels, runModeLabels, runStatusLabels, runStatusTones, type NameOf } from "./describe";
import { RetryRunButton } from "./RetryRunButton";
import { RunTraceView } from "./RunTraceView";

interface RunItemProps {
  workflowId: string;
  run: WorkflowRun;
  canRetry: boolean;
  nameOf: NameOf;
}

export function RunItem({ workflowId, run, canRetry, nameOf }: RunItemProps) {
  const path = useAccountPath();
  const channel = run.input.channel === "email" || run.input.channel === "whatsapp" || run.input.channel === "website" ? channelLabels[run.input.channel] : run.input.channel;
  return (
    <li className="grid gap-3 rounded-lg border border-border p-4">
      <div className="flex flex-wrap items-center gap-2 text-sm">
        <Badge variant={runStatusTones[run.status]}>{runStatusLabels[run.status]}</Badge>
        <span className="text-muted-foreground">{runModeLabels[run.mode]}</span>
        <time className="text-xs text-muted-foreground" dateTime={run.started_at} title={dateTime(run.started_at)}>
          {relativeTime(run.started_at)}
        </time>
      </div>
      {run.mode === "retry" ? <p className="text-sm text-muted-foreground">Retry of an earlier failed attempt{run.retried_by ? `, started by ${run.retried_by}` : ""}.</p> : null}
      {run.error ? <p className="text-sm text-destructive">{run.error}</p> : null}
      <div className="flex flex-wrap gap-3 text-sm">
        {run.conversation_id ? <Link to={path("inbox", run.conversation_id)}>Open conversation</Link> : null}
        {canRetry && run.can_retry ? <RetryRunButton workflowId={workflowId} run={run} /> : null}
      </div>
      <details className="rounded-md bg-muted/50 p-3 text-sm">
        <summary>Details</summary>
        <dl className="mt-3 grid gap-1 sm:grid-cols-[auto_1fr] sm:gap-x-4">
          <dt className="font-medium">Channel</dt><dd>{channel}</dd>
          {run.input.subject ? (
            <>
              <dt className="font-medium">Subject</dt>
              <dd>{run.input.subject}</dd>
            </>
          ) : null}
          <dt className="font-medium">Message</dt>
          <dd className="whitespace-pre-wrap break-words">{run.input.body || "(empty)"}</dd>
        </dl>
        <RunTraceView run={run} nameOf={nameOf} />
      </details>
    </li>
  );
}
