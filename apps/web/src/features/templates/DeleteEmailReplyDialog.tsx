import { ConfirmDialog } from "@/shared/ui/ConfirmDialog";
import { errorText } from "@/shared/ui/States";
import { useToast } from "@/shared/ui/Toast";
import { useDeleteEmailReplyTemplate, type EmailReplyTemplate } from "./api";

export function DeleteEmailReplyDialog({ reply, onClose }: { reply: EmailReplyTemplate; onClose: () => void }) {
  const remove = useDeleteEmailReplyTemplate();
  const toast = useToast();
  const confirm = () => {
    remove.mutate(reply.id, {
      onSuccess: () => {
        toast.success("Email reply deleted");
        onClose();
      },
      onError: (error) => { toast.error(errorText(error)); },
    });
  };
  return (
    <ConfirmDialog open title="Delete email reply?" confirmLabel="Delete" tone="danger" pending={remove.isPending} onConfirm={confirm} onClose={onClose}>
      <p>
        <strong>{reply.label}</strong> will be removed for everyone in this workspace. Emails already sent are not
        affected.
      </p>
    </ConfirmDialog>
  );
}
