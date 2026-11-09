import { Stat } from "@/shared/ui/stat";
import type { QueueSummary as Summary } from "./queue";

/** Headline counts for the active queue. */
export function QueueSummary({ summary }: { summary: Summary }) {
  return (
    <section aria-label="Active escalations" className="grid gap-3 sm:grid-cols-3"><Stat label="Needs attention" value={summary.total} /><Stat label="Overdue SLA" value={summary.overdue} detail={summary.overdue > 0 ? "Needs a response" : "None overdue"} /><Stat label="Unassigned" value={summary.unassigned} detail={summary.unassigned > 0 ? "Assign an owner" : "All have an owner"} /></section>
  );
}
