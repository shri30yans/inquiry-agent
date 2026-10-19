import { Link } from "react-router";
import { CheckCircle2, History } from "lucide-react";
import { useAccountPath } from "@/features/session/workspace";
import { EmptyState } from "@/shared/ui/empty-state";
import type { EscalationQueueItem, EscalationView } from "./api";
import { EscalationRow } from "./EscalationRow";
import type { QueueFilter } from "./queue";

interface EscalationListProps {
  items: EscalationQueueItem[];
  view: EscalationView;
  filter: QueueFilter;
  now: Date;
}

export function EscalationList({ items, view, filter, now }: EscalationListProps) {
  if (items.length === 0) return <QueueEmpty view={view} filter={filter} />;
  return (
    <ul className="divide-y divide-border rounded-lg border border-border bg-card">
      {items.map((item) => (
        <EscalationRow key={item.id} item={item} now={now} showStatus={view === "history"} />
      ))}
    </ul>
  );
}

function QueueEmpty({ view, filter }: { view: EscalationView; filter: QueueFilter }) {
  const path = useAccountPath();
  if (view === "history") {
    return (
      <EmptyState
        icon={<History size={20} aria-hidden />}
        title="No escalations yet"
        description="Every escalation is kept here after it is raised, including ones that have since been resolved."
      />
    );
  }
  if (filter !== "all") {
    return (
      <EmptyState
        icon={<CheckCircle2 size={20} aria-hidden />}
        title={filter === "overdue" ? "No escalation is past its SLA" : "Every escalation has an owner"}
        action={<Link to={{ search: "" }}>Show all active escalations</Link>}
      />
    );
  }
  return (
    <EmptyState
      icon={<CheckCircle2 size={20} aria-hidden />}
      title="Nothing needs attention"
      description="A conversation lands here when an inbound message matches an escalation rule, a message rule escalates it, or a teammate escalates it from the inbox."
      action={<Link to={path("assistant", "escalations")}>Review escalation rules</Link>}
    />
  );
}
