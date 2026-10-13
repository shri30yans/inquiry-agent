import { Link } from "react-router";
import { MessageSquare } from "lucide-react";
import { useWorkspacePath } from "@/features/session/workspace";
import { initials } from "@/shared/lib/format";
import type { Lead, LeadStage } from "./api";
import { conversationLabel, contactLine, followUp } from "./leadDisplay";
import { StageSelect } from "./LeadControls";
import { formatMoney } from "./money";
import styles from "./LeadCard.module.css";

interface LeadCardProps {
  lead: Lead;
  /** Search string that opens this lead's edit dialog. */
  editSearch: string;
  onStageChange: (lead: Lead, stage: LeadStage) => void;
}

/** One opportunity on the board. Drag it to another column, or use its stage menu. */
export function LeadCard({ lead, editSearch, onStageChange }: LeadCardProps) {
  const path = useWorkspacePath();
  const due = followUp(lead);
  const owner = lead.owner_name || "Unassigned";
  const titleId = `lead-${lead.id}`;

  return (
    <article
      className={styles.card}
      aria-labelledby={titleId}
      draggable
      onDragStart={(event) => {
        event.dataTransfer.effectAllowed = "move";
        event.dataTransfer.setData("text/plain", lead.id);
      }}
    >
      <Link id={titleId} className={styles.title} to={{ search: editSearch }}>
        {lead.title}
      </Link>
      <p className={styles.contact}>{contactLine(lead) || "No contact details"}</p>
      {lead.value_minor !== null ? <p className={styles.value}>{formatMoney(lead.value_minor, lead.currency)}</p> : null}
      {lead.next_step ? <p className={styles.nextStep}>Next: {lead.next_step}</p> : null}
      {lead.conversation_id ? (
        <Link className={styles.conversation} to={path("inbox", lead.conversation_id)}>
          <MessageSquare size={13} aria-hidden />
          <span>{conversationLabel(lead)}</span>
        </Link>
      ) : null}
      <footer className={styles.footer}>
        <span className={styles.owner} title={owner}>
          <span className={styles.avatar} aria-hidden>
            {lead.owner_name ? initials(lead.owner_name) : "–"}
          </span>
          <span className={styles.ownerName}>{owner}</span>
        </span>
        {due ? (
          <span className={due.overdue ? styles.overdue : styles.due}>
            {due.overdue ? "Overdue" : "Follow up"} · {due.date}
          </span>
        ) : null}
      </footer>
      <StageSelect lead={lead} onChange={onStageChange} />
    </article>
  );
}
