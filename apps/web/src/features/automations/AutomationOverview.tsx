import { Badge } from "@/shared/ui/badge";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/shared/ui/card";
import type { WorkflowSummary } from "./api";
import { toDraftDefinition } from "./definition";
import { workflowStatusLabels, workflowStatusTones } from "./describe";
import { FlowMap } from "./FlowMap";
import { SimulationPanel } from "./SimulationPanel";
import { useTeammates } from "./useTeammates";

/** A read-only view of a message rule for teammates who cannot change it. */
export function AutomationOverview({ workflow }: { workflow: WorkflowSummary }) {
  const { nameOf } = useTeammates();
  const definition = toDraftDefinition(workflow.definition);
  return (
    <>
      <Card><CardHeader className="flex flex-wrap items-start justify-between gap-4"><div><CardTitle>{workflow.name}</CardTitle><CardDescription>{workflow.description || "No description."}</CardDescription></div><Badge variant={workflowStatusTones[workflow.status]}>{workflowStatusLabels[workflow.status]}</Badge></CardHeader><CardContent className="grid gap-4">
        <p className="text-sm text-muted-foreground">Showing the latest saved version ({workflow.version}). Only workspace admins can change or publish message rules.</p>
        <FlowMap definition={definition} nameOf={nameOf} />
      </CardContent></Card>
      <SimulationPanel workflowId={workflow.id} definition={definition} nameOf={nameOf} />
    </>
  );
}
