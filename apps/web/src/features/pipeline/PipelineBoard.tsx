import type { Lead, LeadStage } from "./api";
import { StageColumn } from "./StageColumn";
import { STAGES } from "./stages";
import styles from "./PipelineBoard.module.css";

interface PipelineBoardProps {
  leads: Lead[];
  /** When the list is filtered to one stage, only that column is shown. */
  stageFilter: LeadStage | "";
  editSearch: (leadId: string) => string;
  onStageChange: (lead: Lead, stage: LeadStage) => void;
}

export function PipelineBoard({ leads, stageFilter, editSearch, onStageChange }: PipelineBoardProps) {
  const stages = stageFilter ? STAGES.filter((stage) => stage.id === stageFilter) : STAGES;
  const dropLead = (leadId: string, stage: LeadStage) => {
    const lead = leads.find((item) => item.id === leadId);
    if (lead) onStageChange(lead, stage);
  };

  return (
    <div className={styles.board} aria-label="Leads by stage" role="region">
      {stages.map((stage) => (
        <StageColumn
          key={stage.id}
          stage={stage}
          leads={leads.filter((lead) => lead.stage === stage.id)}
          editSearch={editSearch}
          onDropLead={dropLead}
          onStageChange={onStageChange}
        />
      ))}
    </div>
  );
}
