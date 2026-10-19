import { useSearchParams } from "react-router";
import { RefreshCw } from "lucide-react";
import { Button } from "@/shared/ui/button";
import { Card, CardContent } from "@/shared/ui/card";
import { ErrorState } from "@/shared/ui/error-state";
import { LoadingState } from "@/shared/ui/loading-state";
import { PageHeader } from "@/shared/ui/page-header";
import { useNow } from "@/shared/lib/useNow";
import { useEscalationQueue } from "@/features/escalations/api";
import { EscalationList } from "@/features/escalations/EscalationList";
import { filterQueue, parseFilter, parseView, summarizeQueue } from "@/features/escalations/queue";
import { QueueSummary } from "@/features/escalations/QueueSummary";
import { InboxSidebar } from "./InboxSidebar";
import { QueueTabs } from "@/features/escalations/QueueTabs";

/** The Needs attention queue: escalated conversations ordered by SLA urgency. */
export function EscalationsPage() {
  const [params] = useSearchParams();
  const view = parseView(params.get("view"));
  const filter = view === "active" ? parseFilter(params.get("filter")) : "all";
  const queue = useEscalationQueue(view);
  const now = useNow();

  return (
    <div className="flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden min-[901px]:flex-row">
      <InboxSidebar attention />
      <div className="min-h-0 min-w-0 flex-1 overflow-auto">
        <div className="grid gap-5 p-4 sm:p-6">
          <PageHeader title="Needs attention" description="Conversations escalated for a person. Overdue SLAs come first, then the nearest deadline. Open one to reply or reassign it." actions={<Button variant="outline" disabled={queue.isFetching} onClick={() => { void queue.refetch(); }}><RefreshCw size={15} aria-hidden />{queue.isFetching ? "Refreshing…" : "Refresh"}</Button>} />
          <QueueTabs view={view} filter={filter} />
          {view === "active" && queue.data ? <QueueSummary summary={summarizeQueue(queue.data, now)} /> : null}
          <Card><CardContent className="p-0">
            {queue.isPending ? (
              <LoadingState label="Loading escalations" />
            ) : queue.isError ? (
              <ErrorState error={queue.error} onRetry={() => { void queue.refetch(); }} />
            ) : (
              <EscalationList items={filterQueue(queue.data, filter, now)} view={view} filter={filter} now={now} />
            )}
          </CardContent></Card>
        </div>
      </div>
    </div>
  );
}
