import { useState } from "react";
import { RotateCcw } from "lucide-react";
import { Button } from "@/shared/ui/button";
import { AlertDialog, AlertDialogAction, AlertDialogCancel, AlertDialogContent, AlertDialogDescription, AlertDialogFooter, AlertDialogHeader, AlertDialogTitle } from "@/shared/ui/alert-dialog";
import { toast } from "sonner";
import { useRetryWorkflowRun, type WorkflowRun } from "./api";

/** The one retry the server permits for a failed or stalled attempt. */
export function RetryRunButton({ workflowId, run }: { workflowId: string; run: WorkflowRun }) {
  const retry = useRetryWorkflowRun(workflowId);
  const [open, setOpen] = useState(false);
  const stalled = run.status === "running";

  async function confirm() {
    try { const result = await retry.mutateAsync(run.id); if (result.status === "completed") toast.success("Retry completed"); else toast.error(`Retry failed: ${result.error ?? "an action failed"}`); }
    catch (error) { toast.error(error instanceof Error ? error.message : "Could not retry this run."); }
    finally { setOpen(false); }
  }

  return (
    <>
      <Button size="sm" variant="outline" onClick={() => { setOpen(true); }}><RotateCcw size={15} aria-hidden />
        {stalled ? "Recover stalled run" : "Retry"}
      </Button>
      <AlertDialog open={open} onOpenChange={(next) => { if (!next && !retry.isPending) setOpen(false); }}><AlertDialogContent><AlertDialogHeader><AlertDialogTitle>{stalled ? "Recover this stalled run?" : "Retry this run?"}</AlertDialogTitle><AlertDialogDescription>{stalled ? "This attempt has been running for more than five minutes and is treated as stalled. " : ""}
          The retry runs the actions again using the rule version and message saved with this run, not the rule as it is now. Actions from a failed attempt were rolled back, so none are applied twice.
          Each attempt can be retried once. If the retry fails, retry the newer attempt instead.</AlertDialogDescription></AlertDialogHeader><AlertDialogFooter><AlertDialogCancel disabled={retry.isPending}>Cancel</AlertDialogCancel><AlertDialogAction disabled={retry.isPending} onClick={(event) => { event.preventDefault(); void confirm(); }}>{retry.isPending ? "Retrying…" : stalled ? "Recover" : "Retry"}</AlertDialogAction></AlertDialogFooter></AlertDialogContent></AlertDialog>
    </>
  );
}
