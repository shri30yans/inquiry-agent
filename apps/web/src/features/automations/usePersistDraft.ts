import { useNavigate } from "react-router";
import { useWorkspacePath } from "@/features/session/workspace";
import { useToast } from "@/shared/ui/Toast";
import { useWorkflowMutations, type WorkflowSave, type WorkflowSummary } from "./api";
import type { AutomationDraft } from "./draftReducer";

export function toSaveBody(draft: AutomationDraft): WorkflowSave {
  return { name: draft.name.trim(), description: draft.description.trim(), definition: draft.definition };
}

/**
 * Saves the editor's draft: creates the automation (and opens it) or updates
 * its draft version. Failures stay available through `error` for inline display.
 */
export function usePersistDraft(workflow: WorkflowSummary | undefined) {
  const { create, update } = useWorkflowMutations();
  const navigate = useNavigate();
  const path = useWorkspacePath();
  const toast = useToast();
  const mutation = workflow ? update : create;

  async function save(draft: AutomationDraft): Promise<boolean> {
    const body = toSaveBody(draft);
    try {
      if (workflow) {
        await update.mutateAsync({ workflowId: workflow.id, body });
      } else {
        const { id } = await create.mutateAsync(body);
        void navigate(path("automations", id));
      }
      toast.success("Draft saved");
      return true;
    } catch {
      return false;
    }
  }

  return { save, pending: mutation.isPending, error: mutation.error };
}
