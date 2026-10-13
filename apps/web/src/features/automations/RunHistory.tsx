import { History } from "lucide-react";
import { Panel } from "@/shared/ui/Page";
import { EmptyState, ErrorState, LoadingState } from "@/shared/ui/States";
import { useWorkflowRuns } from "./api";
import { RunItem } from "./RunItem";
import { useTeammates } from "./useTeammates";
import styles from "./RunHistory.module.css";

/** The latest 100 runs of one automation, newest first. */
export function RunHistory({ workflowId, canRetry }: { workflowId: string; canRetry: boolean }) {
  const runs = useWorkflowRuns(workflowId);
  const { nameOf } = useTeammates();
  return (
    <Panel title="Run history" description="Each new incoming message checked by the published version creates a run. The latest 100 are shown.">
      {runs.isPending ? <LoadingState label="Loading runs" /> : null}
      {runs.isError ? <ErrorState error={runs.error} onRetry={() => void runs.refetch()} /> : null}
      {runs.data?.items.length === 0 ? (
        <EmptyState icon={<History size={20} aria-hidden />} title="No runs yet" description="Once this automation is published, every new incoming message it checks appears here with what it did." />
      ) : null}
      {runs.data?.items.length ? (
        <ol className={styles.list}>
          {runs.data.items.map((run) => (
            <RunItem key={run.id} workflowId={workflowId} run={run} canRetry={canRetry} nameOf={nameOf} />
          ))}
        </ol>
      ) : null}
    </Panel>
  );
}
