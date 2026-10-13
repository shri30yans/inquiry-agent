import { ConfirmDialog } from "@/shared/ui/ConfirmDialog";
import { errorText } from "@/shared/ui/States";
import { useToast } from "@/shared/ui/Toast";
import { useDeleteEscalationRule, type EscalationRule } from "./api";

interface DeleteRuleDialogProps {
  rule: EscalationRule | null;
  onClose: () => void;
}

/** Confirms a deletion. Past escalations keep their reason text; only future matching stops. */
export function DeleteRuleDialog({ rule, onClose }: DeleteRuleDialogProps) {
  const remove = useDeleteEscalationRule();
  const toast = useToast();

  function confirm() {
    if (!rule) return;
    remove.mutate(rule.id, {
      onSuccess: () => {
        toast.success(`Deleted rule “${rule.name}”`);
        onClose();
      },
      onError: (error) => { toast.error(errorText(error)); },
    });
  }

  return (
    <ConfirmDialog open={rule !== null} title="Delete this rule?" confirmLabel="Delete rule" tone="danger" pending={remove.isPending} onConfirm={confirm} onClose={onClose}>
      {rule ? (
        <p>
          New messages containing <q>{rule.match_text}</q> will no longer be escalated by “{rule.name}”. Conversations it already
          escalated stay where they are, and their escalation reason is kept.
        </p>
      ) : null}
    </ConfirmDialog>
  );
}
