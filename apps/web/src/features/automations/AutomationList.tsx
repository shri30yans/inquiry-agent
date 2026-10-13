import { NavLink } from "react-router";
import { useWorkspacePath } from "@/features/session/workspace";
import { relativeTime } from "@/shared/lib/format";
import { Badge } from "@/shared/ui/Badge";
import type { WorkflowSummary } from "./api";
import { workflowStatusLabels, workflowStatusTones } from "./describe";
import styles from "./AutomationList.module.css";

interface AutomationListProps {
  items: WorkflowSummary[];
  selectedId: string | undefined;
}

export function AutomationList({ items, selectedId }: AutomationListProps) {
  const path = useWorkspacePath();
  return (
    <nav aria-label="Automations" className={styles.nav}>
      <ul className={styles.list}>
        {items.map((item) => (
          <li key={item.id}>
            <NavLink
              to={path("automations", item.id)}
              className={[styles.item, item.id === selectedId ? styles.selected : ""].filter(Boolean).join(" ")}
              aria-current={item.id === selectedId ? "page" : undefined}
            >
              <span className={styles.name}>{item.name}</span>
              <span className={styles.meta}>
                <Badge tone={workflowStatusTones[item.status]}>{workflowStatusLabels[item.status]}</Badge>
                <span>v{item.version}</span>
                <span aria-hidden>·</span>
                <span>Updated {relativeTime(item.updated_at)}</span>
              </span>
            </NavLink>
          </li>
        ))}
      </ul>
    </nav>
  );
}
