import { useSearchParams } from "react-router";
import { RefreshCw } from "lucide-react";
import { Button } from "@/shared/ui/Button";
import { Page, Panel } from "@/shared/ui/Page";
import { ErrorState, LoadingState } from "@/shared/ui/States";
import { useNow } from "@/shared/lib/useNow";
import { useEscalationQueue } from "./api";
import { EscalationList } from "./EscalationList";
import { filterQueue, parseFilter, parseView, summarizeQueue } from "./queue";
import { QueueSummary } from "./QueueSummary";
import { QueueTabs } from "./QueueTabs";

/** The Needs attention queue: escalated conversations ordered by SLA urgency. */
export function EscalationsPage() {
  const [params] = useSearchParams();
  const view = parseView(params.get("view"));
  const filter = view === "active" ? parseFilter(params.get("filter")) : "all";
  const queue = useEscalationQueue(view);
  const now = useNow();

  return (
    <Page
      title="Needs attention"
      description="Conversations escalated for a person. Overdue SLAs come first, then the nearest deadline. Open one to reply or reassign it."
      actions={
        <Button icon={<RefreshCw size={15} aria-hidden />} pending={queue.isFetching} onClick={() => void queue.refetch()}>
          Refresh
        </Button>
      }
    >
      <QueueTabs view={view} filter={filter} />
      {view === "active" && queue.data ? <QueueSummary summary={summarizeQueue(queue.data, now)} /> : null}
      <Panel>
        {queue.isPending ? (
          <LoadingState label="Loading escalations" />
        ) : queue.isError ? (
          <ErrorState error={queue.error} onRetry={() => void queue.refetch()} />
        ) : (
          <EscalationList items={filterQueue(queue.data, filter, now)} view={view} filter={filter} now={now} />
        )}
      </Panel>
    </Page>
  );
}
