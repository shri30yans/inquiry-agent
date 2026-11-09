import { NavLink } from "react-router";
import { useAccountPath } from "@/features/session/workspace";
import { relativeTime } from "@/shared/lib/format";
import { Badge } from "@/shared/ui/badge";
import type { WorkflowSummary } from "./api";
import { workflowStatusLabels, workflowStatusTones } from "./describe";

interface AutomationListProps {
  items: WorkflowSummary[];
  selectedId: string | undefined;
}

export function AutomationList({ items, selectedId }: AutomationListProps) {
  const path = useAccountPath();
  return (
    <nav aria-label="Message rules"><ul className="grid gap-2">
        {items.map((item) => (
          <li key={item.id}>
            <NavLink
              to={path("assistant", "rules", item.id)}
              className="grid gap-2 rounded-lg border border-border p-4 text-foreground hover:bg-muted/50 focus-visible:outline-none focus-visible:ring-[3px] focus-visible:ring-ring aria-[current=page]:border-primary"
              aria-current={item.id === selectedId ? "page" : undefined}
            >
              <span className="font-medium">{item.name}</span>
              <span className="flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
                <Badge variant={workflowStatusTones[item.status]}>{workflowStatusLabels[item.status]}</Badge>
                <span>v{item.version}</span>
                <span aria-hidden>·</span>
                <span>Updated {relativeTime(item.updated_at)}</span>
              </span>
            </NavLink>
          </li>
        ))}
      </ul></nav>
  );
}
