import { Link } from "react-router";
import { useAccountPath } from "@/features/session/workspace";
import { relativeTime } from "@/shared/lib/format";
import { Badge } from "@/shared/ui/badge";
import type { AttentionItem } from "./api";
import { attentionTitle, slaStatus } from "./home";

interface AttentionListProps {
  items: AttentionItem[];
  now: Date;
}

/** The most urgent escalations, in the queue's own order (overdue first). */
export function AttentionList({ items, now }: AttentionListProps) {
  const path = useAccountPath();
  return (
    <ul className="divide-y divide-border">
      {items.map((item) => {
        const sla = slaStatus(item, now);
        return (
          <li key={item.id}>
            <Link to={path("inbox", item.conversation_id)} className="flex flex-wrap items-center justify-between gap-3 p-4 transition-colors hover:bg-accent focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring">
              <span className="grid min-w-0 gap-1">
                <strong>{attentionTitle(item)}</strong>
                <span className="text-sm text-muted-foreground">{item.reason}</span>
              </span>
              <span className="flex flex-wrap items-center gap-3 text-xs text-muted-foreground">
                {sla ? <Badge variant={sla.overdue ? "destructive" : "secondary"}>{sla.text}</Badge> : null}
                <span>{item.assignee_name || "Unassigned"}</span>
                <time dateTime={item.created_at}>{relativeTime(item.created_at, now)}</time>
              </span>
            </Link>
          </li>
        );
      })}
    </ul>
  );
}
