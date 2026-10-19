import type { WorkflowSummary } from "./api";
import { AutomationEditor } from "./AutomationEditor";
import { AutomationOverview } from "./AutomationOverview";
import { toDraftDefinition } from "./definition";
import type { AutomationDraft } from "./draftReducer";
import { RunHistory } from "./RunHistory";

export function draftFromWorkflow(workflow: WorkflowSummary): AutomationDraft {
  return { name: workflow.name, description: workflow.description, definition: toDraftDefinition(workflow.definition) };
}

/** One message rule: editable for admins, readable for everyone, with its run history. */
export function AutomationDetail({ workflow, canManage }: { workflow: WorkflowSummary; canManage: boolean }) {
  return (
    <>
      {canManage ? <AutomationEditor key={workflow.id} workflow={workflow} initial={draftFromWorkflow(workflow)} /> : <AutomationOverview workflow={workflow} />}
      <RunHistory workflowId={workflow.id} canRetry={canManage} />
    </>
  );
}
