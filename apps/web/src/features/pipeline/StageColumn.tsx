import { useState, type DragEvent } from "react";
import type { Lead, LeadStage } from "./api";
import { LeadCard } from "./LeadCard";
import { formatTotals, totalsByCurrency } from "./money";
import type { StageInfo } from "./stages";
import styles from "./StageColumn.module.css";

interface StageColumnProps {
  stage: StageInfo;
  leads: Lead[];
  editSearch: (leadId: string) => string;
  onDropLead: (leadId: string, stage: LeadStage) => void;
  onStageChange: (lead: Lead, stage: LeadStage) => void;
}

export function StageColumn({ stage, leads, editSearch, onDropLead, onStageChange }: StageColumnProps) {
  const [dropTarget, setDropTarget] = useState(false);
  const total = formatTotals(totalsByCurrency(leads));
  const headingId = `stage-${stage.id}`;

  const drop = (event: DragEvent) => {
    event.preventDefault();
    setDropTarget(false);
    const leadId = event.dataTransfer.getData("text/plain");
    if (leadId) onDropLead(leadId, stage.id);
  };

  return (
    <section
      className={[styles.column, dropTarget ? styles.dropTarget : ""].filter(Boolean).join(" ")}
      aria-labelledby={headingId}
      onDragOver={(event) => {
        event.preventDefault();
        event.dataTransfer.dropEffect = "move";
        setDropTarget(true);
      }}
      onDragLeave={(event) => {
        if (!(event.relatedTarget instanceof Node && event.currentTarget.contains(event.relatedTarget))) setDropTarget(false);
      }}
      onDrop={drop}
    >
      <header className={styles.header}>
        <div className={styles.titleRow}>
          <h2 id={headingId} className={styles.title}>
            {stage.label}
          </h2>
          <span className={styles.count} aria-label={`${leads.length} ${leads.length === 1 ? "lead" : "leads"}`}>
            {leads.length}
          </span>
        </div>
        <p className={styles.hint}>{stage.hint}</p>
        {total ? <p className={styles.total}>{total}</p> : null}
      </header>
      <div className={styles.cards}>
        {leads.length ? (
          leads.map((lead) => <LeadCard key={lead.id} lead={lead} editSearch={editSearch(lead.id)} onStageChange={onStageChange} />)
        ) : (
          <p className={styles.empty}>No leads in {stage.label.toLowerCase()}</p>
        )}
      </div>
    </section>
  );
}
