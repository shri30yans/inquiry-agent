import { AlertDialog, AlertDialogAction, AlertDialogCancel, AlertDialogContent, AlertDialogDescription, AlertDialogFooter, AlertDialogHeader, AlertDialogTitle } from "@/shared/ui/alert-dialog";
import { useDeleteEscalationRule, type EscalationRule } from "./api";
import { toast } from "sonner";

export function DeleteRuleDialog({ rule, onClose }: { rule: EscalationRule | null; onClose: () => void }) {
  const remove = useDeleteEscalationRule();
  async function confirm() { if (!rule) return; try { await remove.mutateAsync(rule.id); toast.success(`Deleted rule “${rule.name}”`); onClose(); } catch (error) { toast.error(error instanceof Error ? error.message : "Could not delete this rule."); } }
  return <AlertDialog open={rule !== null} onOpenChange={(open) => { if (!open && !remove.isPending) onClose(); }}><AlertDialogContent><AlertDialogHeader><AlertDialogTitle>Delete this rule?</AlertDialogTitle><AlertDialogDescription>{rule ? <>New messages containing <q>{rule.match_text}</q> will no longer be escalated by “{rule.name}”. Existing escalations stay as they are.</> : null}</AlertDialogDescription></AlertDialogHeader><AlertDialogFooter><AlertDialogCancel disabled={remove.isPending}>Cancel</AlertDialogCancel><AlertDialogAction disabled={remove.isPending} onClick={(event) => { event.preventDefault(); void confirm(); }}>{remove.isPending ? "Deleting…" : "Delete rule"}</AlertDialogAction></AlertDialogFooter></AlertDialogContent></AlertDialog>;
}
