import { AlertDialog, AlertDialogAction, AlertDialogCancel, AlertDialogContent, AlertDialogDescription, AlertDialogFooter, AlertDialogHeader, AlertDialogTitle } from "@/shared/ui/alert-dialog";
import { errorMessage } from "./errorMessage";
import { toast } from "sonner";
import { useDeleteWhatsAppTemplate, type WhatsAppTemplate } from "./api";

export function DeleteWhatsAppTemplateDialog({ template, onClose }: { template: WhatsAppTemplate; onClose: () => void }) {
  const remove = useDeleteWhatsAppTemplate();
  const confirm = () => {
    remove.mutate(template.id, {
      onSuccess: () => {
        toast.success("Template deleted");
        onClose();
      },
      onError: (error) => { toast.error(errorMessage(error)); },
    });
  };
  return (
    <AlertDialog open onOpenChange={(open) => { if (!open && !remove.isPending) onClose(); }}><AlertDialogContent><AlertDialogHeader><AlertDialogTitle>Delete WhatsApp template?</AlertDialogTitle><AlertDialogDescription><strong>{template.label}</strong> will no longer be available to send from Inquiry. The template itself stays approved in Meta.</AlertDialogDescription></AlertDialogHeader><AlertDialogFooter><AlertDialogCancel disabled={remove.isPending}>Cancel</AlertDialogCancel><AlertDialogAction disabled={remove.isPending} onClick={(event) => { event.preventDefault(); confirm(); }}>Delete</AlertDialogAction></AlertDialogFooter></AlertDialogContent></AlertDialog>
  );
}
