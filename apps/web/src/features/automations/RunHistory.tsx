import { History } from "lucide-react";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/shared/ui/card";
import { EmptyState } from "@/shared/ui/empty-state";
import { ErrorState } from "@/shared/ui/error-state";
import { LoadingState } from "@/shared/ui/loading-state";
import { useWorkflowRuns } from "./api";
import { RunItem } from "./RunItem";
import { useTeammates } from "./useTeammates";

/** The latest 100 runs of one message rule, newest first. */
export function RunHistory({ workflowId, canRetry }: { workflowId: string; canRetry: boolean }) {
  const runs = useWorkflowRuns(workflowId);
  const { nameOf } = useTeammates();
  return (
    <Card><CardHeader><CardTitle>Run history</CardTitle><CardDescription>Each new incoming message checked by the published version creates a run. The latest 100 are shown.</CardDescription></CardHeader><CardContent className="grid gap-4">
      {runs.isPending ? <LoadingState label="Loading runs" /> : null}
      {runs.isError ? <ErrorState error={runs.error} onRetry={() => { void runs.refetch(); }} /> : null}
      {runs.data?.items.length === 0 ? (
        <EmptyState icon={<History size={20} aria-hidden />} title="No runs yet" description="Once this message rule is published, every new incoming message it checks appears here with what it did." />
      ) : null}
      {runs.data?.items.length ? (
        <ol className="grid gap-3">
          {runs.data.items.map((run) => (
            <RunItem key={run.id} workflowId={workflowId} run={run} canRetry={canRetry} nameOf={nameOf} />
          ))}
        </ol>
      ) : null}
    </CardContent></Card>
  );
}
