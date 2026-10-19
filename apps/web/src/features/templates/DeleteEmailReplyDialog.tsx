import { AlertDialog, AlertDialogAction, AlertDialogCancel, AlertDialogContent, AlertDialogDescription, AlertDialogFooter, AlertDialogHeader, AlertDialogTitle } from "@/shared/ui/alert-dialog";
import { errorMessage } from "./errorMessage";
import { toast } from "sonner";
import { useDeleteEmailReplyTemplate, type EmailReplyTemplate } from "./api";

export function DeleteEmailReplyDialog({ reply, onClose }: { reply: EmailReplyTemplate; onClose: () => void }) {
  const remove = useDeleteEmailReplyTemplate();
  const confirm = () => {
    remove.mutate(reply.id, {
      onSuccess: () => {
        toast.success("Email reply deleted");
        onClose();
      },
      onError: (error) => { toast.error(errorMessage(error)); },
    });
  };
  return (
    <AlertDialog open onOpenChange={(open) => { if (!open && !remove.isPending) onClose(); }}><AlertDialogContent><AlertDialogHeader><AlertDialogTitle>Delete email reply?</AlertDialogTitle><AlertDialogDescription><strong>{reply.label}</strong> will be removed for everyone in this workspace. Emails already sent are not affected.</AlertDialogDescription></AlertDialogHeader><AlertDialogFooter><AlertDialogCancel disabled={remove.isPending}>Cancel</AlertDialogCancel><AlertDialogAction disabled={remove.isPending} onClick={(event) => { event.preventDefault(); confirm(); }}>Delete</AlertDialogAction></AlertDialogFooter></AlertDialogContent></AlertDialog>
  );
}
