import { Link } from "react-router";
import { ChevronRight } from "lucide-react";
import { useWorkspacePath } from "@/features/session/workspace";
import { dateTime, relativeTime } from "@/shared/lib/format";
import { Badge, type Tone } from "@/shared/ui/Badge";
import type { EscalationQueueItem } from "./api";
import { channelLabel, contactLabel, slaLabel, slaState, statusLabel, type SlaState } from "./queue";
import styles from "./EscalationRow.module.css";

interface EscalationRowProps {
  item: EscalationQueueItem;
  now: Date;
  showStatus: boolean;
}

const slaTone: Record<SlaState["kind"], Tone> = { none: "neutral", due: "warning", overdue: "danger", settled: "neutral" };

/** One escalation; the whole row opens its conversation in the inbox. */
export function EscalationRow({ item, now, showStatus }: EscalationRowProps) {
  const path = useWorkspacePath();
  const sla = slaState(item, now);
  return (
    <li>
      <Link to={path("inbox", item.conversation_id)} className={styles.row}>
        <div className={styles.main}>
          <div className={styles.heading}>
            <strong>{contactLabel(item)}</strong>
            <span className={styles.channel}>{channelLabel(item.channel)}</span>
            {showStatus ? <Badge tone={item.status === "needs_attention" ? "warning" : "neutral"}>{statusLabel(item.status)}</Badge> : null}
          </div>
          {item.subject && item.subject !== contactLabel(item) ? <p className={styles.subject}>{item.subject}</p> : null}
          <p className={styles.reason}>{item.reason}</p>
          <p className={styles.meta}>
            <span>{item.assignee_name || "Unassigned"}</span>
            {item.rule_name ? <span>Rule: {item.rule_name}</span> : null}
            <time dateTime={item.created_at} title={dateTime(item.created_at)}>
              Escalated {relativeTime(item.created_at, now)}
            </time>
          </p>
        </div>
        <div className={styles.side}>
          <Badge tone={slaTone[sla.kind]}>{slaLabel(sla)}</Badge>
          <ChevronRight size={16} aria-hidden className={styles.chevron} />
        </div>
      </Link>
    </li>
  );
}
