import { Badge } from "@/shared/ui/Badge";
import { Panel } from "@/shared/ui/Page";
import type { WorkflowSummary } from "./api";
import { toDraftDefinition } from "./definition";
import { workflowStatusLabels, workflowStatusTones } from "./describe";
import { FlowMap } from "./FlowMap";
import { SimulationPanel } from "./SimulationPanel";
import { useTeammates } from "./useTeammates";
import styles from "./AutomationOverview.module.css";

/** A read-only view of an automation for teammates who cannot change it. */
export function AutomationOverview({ workflow }: { workflow: WorkflowSummary }) {
  const { nameOf } = useTeammates();
  const definition = toDraftDefinition(workflow.definition);
  return (
    <>
      <Panel
        title={workflow.name}
        description={workflow.description || "No description."}
        actions={<Badge tone={workflowStatusTones[workflow.status]}>{workflowStatusLabels[workflow.status]}</Badge>}
      >
        <p className={styles.note}>Showing the latest saved version ({workflow.version}). Only workspace admins can change or publish automations.</p>
        <FlowMap definition={definition} nameOf={nameOf} />
      </Panel>
      <SimulationPanel workflowId={workflow.id} definition={definition} nameOf={nameOf} />
    </>
  );
}
