import { Link } from "react-router";
import { ChevronRight } from "lucide-react";
import { useAccountPath } from "@/features/session/workspace";
import { dateTime, relativeTime } from "@/shared/lib/format";
import { Badge } from "@/shared/ui/badge";
import type { EscalationQueueItem } from "./api";
import { channelLabel, contactLabel, slaLabel, slaState, statusLabel, type SlaState } from "./queue";

interface EscalationRowProps {
  item: EscalationQueueItem;
  now: Date;
  showStatus: boolean;
}

const slaTone: Record<SlaState["kind"], "default" | "secondary" | "destructive" | "outline"> = { none: "outline", due: "secondary", overdue: "destructive", settled: "outline" };

/** One escalation; the whole row opens its conversation in the inbox. */
export function EscalationRow({ item, now, showStatus }: EscalationRowProps) {
  const path = useAccountPath();
  const sla = slaState(item, now);
  return (
    <li>
      <Link to={path("inbox", item.conversation_id)} className="flex items-center justify-between gap-4 p-4 text-foreground hover:bg-muted/50 focus-visible:outline-none focus-visible:ring-[3px] focus-visible:ring-ring">
        <div className="grid min-w-0 gap-2">
          <div className="flex flex-wrap items-center gap-2">
            <strong>{contactLabel(item)}</strong>
            <span className="text-xs text-muted-foreground">{channelLabel(item.channel)}</span>
            {showStatus ? <Badge variant={item.status === "needs_attention" ? "secondary" : "outline"}>{statusLabel(item.status)}</Badge> : null}
          </div>
          {item.subject && item.subject !== contactLabel(item) ? <p className="truncate text-sm">{item.subject}</p> : null}
          <p className="line-clamp-2 text-sm text-muted-foreground">{item.reason}</p>
          <p className="flex flex-wrap gap-x-3 text-xs text-muted-foreground">
            <span>{item.assignee_name || "Unassigned"}</span>
            {item.rule_name ? <span>Rule: {item.rule_name}</span> : null}
            <time dateTime={item.created_at} title={dateTime(item.created_at)}>
              Escalated {relativeTime(item.created_at, now)}
            </time>
          </p>
        </div>
        <div className="flex shrink-0 items-center gap-2">
          <Badge variant={slaTone[sla.kind]}>{slaLabel(sla)}</Badge>
          <ChevronRight size={16} aria-hidden className="text-muted-foreground" />
        </div>
      </Link>
    </li>
  );
}
