import { useState } from "react";
import { memberName, useMembers } from "@/features/members/api";
import { errorText } from "@/shared/ui/States";
import { useToast } from "@/shared/ui/Toast";
import { useUpdateLead, type Lead, type LeadStage, type LeadUpdate } from "./api";
import { stageLabel } from "./stages";

/**
 * Quick stage and owner changes from the board and list. A move to Lost waits
 * for a reason, collected by the caller through `lossPending`.
 */
export function useLeadChanges() {
  const update = useUpdateLead();
  const members = useMembers();
  const toast = useToast();
  const [lossPending, setLossPending] = useState<Lead | null>(null);

  // mutateAsync settles per call, so every change reports its own outcome.
  const save = (lead: Lead, change: LeadUpdate, success: string) => {
    update.mutateAsync({ lead, update: { ...change, expected_updated_at: lead.updated_at } }).then(
      () => {
        toast.success(success);
      },
      (cause: unknown) => {
        toast.error(errorText(cause));
      },
    );
  };

  const moveTo = (lead: Lead, stage: LeadStage, lossReason?: string) => {
    const change: LeadUpdate = lossReason === undefined ? { stage } : { stage, loss_reason: lossReason };
    save(lead, change, `Moved “${lead.title}” to ${stageLabel(stage)}`);
  };

  const changeStage = (lead: Lead, stage: LeadStage) => {
    if (stage === lead.stage) return;
    if (stage === "lost") setLossPending(lead);
    else moveTo(lead, stage);
  };

  const confirmLoss = (reason: string) => {
    if (!lossPending) return;
    moveTo(lossPending, "lost", reason);
    setLossPending(null);
  };

  const changeOwner = (lead: Lead, ownerId: string) => {
    if (ownerId === (lead.owner_user_id ?? "")) return;
    const owner = members.data?.find((member) => member.id === ownerId);
    const message = owner ? `Assigned “${lead.title}” to ${memberName(owner)}` : `Unassigned “${lead.title}”`;
    save(lead, { owner_user_id: ownerId }, message);
  };

  return {
    changeStage,
    changeOwner,
    lossPending,
    confirmLoss,
    cancelLoss: () => {
      setLossPending(null);
    },
  };
}
