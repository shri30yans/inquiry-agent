import { Link } from "react-router";
import { useWorkspacePath } from "@/features/session/workspace";
import { relativeTime } from "@/shared/lib/format";
import { Badge } from "@/shared/ui/Badge";
import type { AttentionItem } from "./api";
import { attentionTitle, slaStatus } from "./home";
import styles from "./AttentionList.module.css";

interface AttentionListProps {
  items: AttentionItem[];
  now: Date;
}

/** The most urgent escalations, in the queue's own order (overdue first). */
export function AttentionList({ items, now }: AttentionListProps) {
  const path = useWorkspacePath();
  return (
    <ul className={styles.list}>
      {items.map((item) => {
        const sla = slaStatus(item, now);
        return (
          <li key={item.id}>
            <Link to={path("inbox", item.conversation_id)} className={styles.row}>
              <span className={styles.main}>
                <strong>{attentionTitle(item)}</strong>
                <span className={styles.reason}>{item.reason}</span>
              </span>
              <span className={styles.meta}>
                {sla ? <Badge tone={sla.overdue ? "danger" : "warning"}>{sla.text}</Badge> : null}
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
