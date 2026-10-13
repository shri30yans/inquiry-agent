import { Stat, StatList } from "@/shared/ui/Stat";
import type { QueueSummary as Summary } from "./queue";

/** Headline counts for the active queue. */
export function QueueSummary({ summary }: { summary: Summary }) {
  return (
    <StatList label="Active escalations">
      <Stat label="Needs attention" value={String(summary.total)} />
      <Stat label="Overdue SLA" value={String(summary.overdue)} tone={summary.overdue > 0 ? "danger" : undefined} />
      <Stat label="Unassigned" value={String(summary.unassigned)} tone={summary.unassigned > 0 ? "warning" : undefined} />
    </StatList>
  );
}
