import { Link } from "react-router";
import { CheckCircle2 } from "lucide-react";
import { useAccountPath } from "@/features/session/workspace";
import { formatNumber } from "@/shared/lib/format";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/shared/ui/card";
import { EmptyState } from "@/shared/ui/empty-state";
import { ErrorState } from "@/shared/ui/error-state";
import { LoadingState } from "@/shared/ui/loading-state";
import { useAttentionQueue, useHomeAnalytics } from "./api";
import { AttentionList } from "./AttentionList";
import { countOverdue } from "./home";
import { StatLink } from "./StatLink";

const PREVIEW_SIZE = 5;

/** What needs a person now: counts that open filtered lists, then the most urgent escalations. */
export function AttentionSection({ now }: { now: Date }) {
  const path = useAccountPath();
  const queue = useAttentionQueue();
  const analytics = useHomeAnalytics();
  const conversations = analytics.data?.conversations;
  const overdue = queue.data ? countOverdue(queue.data, now) : undefined;

  return (
    <section className="grid gap-4" aria-labelledby="home-attention">
      <h2 id="home-attention" className="text-lg font-semibold tracking-tight">
        Needs you now
      </h2>
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-4">
        <StatLink
          label="Needs attention"
          value={formatNumber(queue.data?.length)}
          detail="Escalated conversations waiting for a person"
          to={path("inbox", "attention")}
          tone={queue.data?.length ? "warning" : undefined}
        />
        <StatLink
          label="Overdue SLAs"
          value={formatNumber(overdue)}
          detail="Escalations past their response deadline"
          to={`${path("inbox", "attention")}?filter=overdue`}
          tone={overdue ? "danger" : undefined}
        />
        <StatLink
          label="Unassigned"
          value={formatNumber(conversations?.unassigned)}
          detail="Active conversations without an owner"
          to={`${path("inbox")}?assignee=unassigned`}
          tone={conversations?.unassigned ? "warning" : undefined}
        />
        <StatLink
          label="Open"
          value={formatNumber(conversations?.open)}
          detail="Customers waiting on your team"
          to={`${path("inbox")}?status=open`}
        />
      </div>
      {analytics.isError ? <InlineError message="Unassigned and open counts could not be loaded." onRetry={() => void analytics.refetch()} /> : null}
      <Card>
        <CardHeader className="flex-row items-start justify-between gap-3"><div className="grid gap-1"><CardTitle>Most urgent</CardTitle><CardDescription>Overdue first, then the nearest SLA.</CardDescription></div><Link to={path("inbox", "attention")} className="text-sm font-medium text-primary underline-offset-4 hover:underline">View all</Link></CardHeader>
        <CardContent className="p-0">
        {queue.isPending ? (
          <LoadingState label="Loading escalations" />
        ) : queue.isError ? (
          <ErrorState error={queue.error} onRetry={() => void queue.refetch()} />
        ) : queue.data.length === 0 ? (
          <EmptyState
            icon={<CheckCircle2 size={20} aria-hidden />}
            title="Nothing is escalated"
            description="Conversations appear here when an escalation rule matches, a message rule escalates, or a teammate escalates from the inbox."
          />
        ) : (
          <AttentionList items={queue.data.slice(0, PREVIEW_SIZE)} now={now} />
        )}
        </CardContent>
      </Card>
    </section>
  );
}

function InlineError({ message, onRetry }: { message: string; onRetry: () => void }) {
  return (
    <p className="rounded-md border border-destructive/30 bg-destructive/10 p-3 text-sm text-destructive" role="alert">
      {message}{" "}
      <button type="button" className="font-medium underline underline-offset-4 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring" onClick={onRetry}>
        Try again
      </button>
    </p>
  );
}
