import { useState } from "react";
import { RotateCcw } from "lucide-react";
import { Button } from "@/shared/ui/Button";
import { ConfirmDialog } from "@/shared/ui/ConfirmDialog";
import { errorText } from "@/shared/ui/States";
import { useToast } from "@/shared/ui/Toast";
import { useRetryWorkflowRun, type WorkflowRun } from "./api";

/** The one retry the server permits for a failed or stalled attempt. */
export function RetryRunButton({ workflowId, run }: { workflowId: string; run: WorkflowRun }) {
  const retry = useRetryWorkflowRun(workflowId);
  const toast = useToast();
  const [open, setOpen] = useState(false);
  const stalled = run.status === "running";

  function confirm() {
    retry.mutate(run.id, {
      onSuccess: (result) => {
        if (result.status === "completed") toast.success("Retry completed");
        else toast.error(`Retry failed: ${result.error ?? "an action failed"}`);
      },
      onError: (error) => { toast.error(errorText(error)); },
      onSettled: () => { setOpen(false); },
    });
  }

  return (
    <>
      <Button size="sm" icon={<RotateCcw size={15} aria-hidden />} onClick={() => { setOpen(true); }}>
        {stalled ? "Recover stalled run" : "Retry"}
      </Button>
      <ConfirmDialog open={open} title={stalled ? "Recover this stalled run?" : "Retry this run?"} confirmLabel={stalled ? "Recover" : "Retry"} pending={retry.isPending} onConfirm={confirm} onClose={() => { setOpen(false); }}>
        {stalled ? <p>This attempt has been running for more than five minutes and is treated as stalled.</p> : null}
        <p>
          The retry runs the actions again using the rule version and message saved with this run, not the rule as it is now. Actions from a failed attempt were rolled back, so none are applied twice.
        </p>
        <p>Each attempt can be retried once. If the retry fails, you can retry that newer attempt instead.</p>
      </ConfirmDialog>
    </>
  );
}
