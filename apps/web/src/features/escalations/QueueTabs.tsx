import { Link } from "react-router";
import type { EscalationView } from "./api";
import { queueFilters, type QueueFilter } from "./queue";
import styles from "./QueueTabs.module.css";

interface QueueTabsProps {
  view: EscalationView;
  filter: QueueFilter;
}

const views: { value: EscalationView; label: string }[] = [
  { value: "active", label: "Active" },
  { value: "history", label: "History" },
];

/** View and filter switches. Both live in the URL so a filtered queue can be shared or reloaded. */
export function QueueTabs({ view, filter }: QueueTabsProps) {
  return (
    <div className={styles.toolbar}>
      <nav aria-label="Queue view" className={styles.group}>
        {views.map((option) => (
          <Link
            key={option.value}
            to={{ search: option.value === "active" ? "" : `?view=${option.value}` }}
            className={styles.option}
            aria-current={view === option.value ? "page" : undefined}
          >
            {option.label}
          </Link>
        ))}
      </nav>
      {view === "active" ? (
        <nav aria-label="Filter active escalations" className={styles.group}>
          {queueFilters.map((option) => (
            <Link
              key={option.value}
              to={{ search: option.value === "all" ? "" : `?filter=${option.value}` }}
              className={styles.option}
              aria-current={filter === option.value ? "page" : undefined}
            >
              {option.label}
            </Link>
          ))}
        </nav>
      ) : null}
    </div>
  );
}
