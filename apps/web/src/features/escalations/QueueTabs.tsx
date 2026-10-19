import { Link } from "react-router";
import type { EscalationView } from "./api";
import { queueFilters, type QueueFilter } from "./queue";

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
    <div className="flex flex-wrap items-center justify-between gap-3">
      <nav aria-label="Queue view" className="flex flex-wrap gap-1 rounded-md bg-muted p-1">
        {views.map((option) => (
          <Link
            key={option.value}
            to={{ search: option.value === "active" ? "" : `?view=${option.value}` }}
            className="rounded px-3 py-1.5 text-sm hover:bg-background focus-visible:outline-none focus-visible:ring-[3px] focus-visible:ring-ring aria-[current=page]:bg-background aria-[current=page]:font-medium"
            aria-current={view === option.value ? "page" : undefined}
          >
            {option.label}
          </Link>
        ))}
      </nav>
      {view === "active" ? (
        <nav aria-label="Filter active escalations" className="flex flex-wrap gap-1">
          {queueFilters.map((option) => (
            <Link
              key={option.value}
              to={{ search: option.value === "all" ? "" : `?filter=${option.value}` }}
              className="rounded px-3 py-1.5 text-sm hover:bg-muted focus-visible:outline-none focus-visible:ring-[3px] focus-visible:ring-ring aria-[current=page]:bg-muted aria-[current=page]:font-medium"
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
