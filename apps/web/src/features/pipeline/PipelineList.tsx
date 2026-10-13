import { Link } from "react-router";
import { useWorkspacePath } from "@/features/session/workspace";
import type { Lead, LeadStage } from "./api";
import { conversationLabel, contactLine, followUp } from "./leadDisplay";
import { OwnerSelect, StageSelect } from "./LeadControls";
import { formatMoney } from "./money";
import styles from "./PipelineList.module.css";

interface PipelineListProps {
  leads: Lead[];
  editSearch: (leadId: string) => string;
  onStageChange: (lead: Lead, stage: LeadStage) => void;
  onOwnerChange: (lead: Lead, ownerId: string) => void;
}

/** Leads as a table, in the server's order: open leads first, soonest follow-up first. */
export function PipelineList({ leads, editSearch, onStageChange, onOwnerChange }: PipelineListProps) {
  return (
    <div className={styles.scroller}>
      <table className={styles.table}>
        <caption className="visually-hidden">Leads, open opportunities first</caption>
        <thead>
          <tr>
            <th scope="col">Opportunity</th>
            <th scope="col">Value</th>
            <th scope="col">Stage</th>
            <th scope="col">Owner</th>
            <th scope="col">Follow up</th>
            <th scope="col">Conversation</th>
          </tr>
        </thead>
        <tbody>
          {leads.map((lead) => (
            <LeadRow key={lead.id} lead={lead} editSearch={editSearch(lead.id)} onStageChange={onStageChange} onOwnerChange={onOwnerChange} />
          ))}
        </tbody>
      </table>
    </div>
  );
}

interface LeadRowProps {
  lead: Lead;
  editSearch: string;
  onStageChange: (lead: Lead, stage: LeadStage) => void;
  onOwnerChange: (lead: Lead, ownerId: string) => void;
}

function LeadRow({ lead, editSearch, onStageChange, onOwnerChange }: LeadRowProps) {
  const path = useWorkspacePath();
  const due = followUp(lead);
  return (
    <tr>
      <th scope="row">
        <Link className={styles.title} to={{ search: editSearch }}>
          {lead.title}
        </Link>
        {contactLine(lead) ? <span className={styles.sub}>{contactLine(lead)}</span> : null}
      </th>
      <td className={styles.value}>{lead.value_minor === null ? <span className={styles.none}>—</span> : formatMoney(lead.value_minor, lead.currency)}</td>
      <td>
        <StageSelect lead={lead} onChange={onStageChange} />
      </td>
      <td>
        <OwnerSelect lead={lead} onChange={onOwnerChange} />
      </td>
      <td>{due ? <span className={due.overdue ? styles.overdue : undefined}>{due.overdue ? `Overdue · ${due.date}` : due.date}</span> : <span className={styles.none}>—</span>}</td>
      <td>
        {lead.conversation_id ? (
          <Link className={styles.conversation} to={path("inbox", lead.conversation_id)}>
            {conversationLabel(lead)}
          </Link>
        ) : (
          <span className={styles.none}>—</span>
        )}
      </td>
    </tr>
  );
}
