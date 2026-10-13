import { ConfirmDialog } from "@/shared/ui/ConfirmDialog";
import { errorText } from "@/shared/ui/States";
import { useToast } from "@/shared/ui/Toast";
import { useDeleteWhatsAppTemplate, type WhatsAppTemplate } from "./api";

export function DeleteWhatsAppTemplateDialog({ template, onClose }: { template: WhatsAppTemplate; onClose: () => void }) {
  const remove = useDeleteWhatsAppTemplate();
  const toast = useToast();
  const confirm = () => {
    remove.mutate(template.id, {
      onSuccess: () => {
        toast.success("Template deleted");
        onClose();
      },
      onError: (error) => { toast.error(errorText(error)); },
    });
  };
  return (
    <ConfirmDialog open title="Delete WhatsApp template?" confirmLabel="Delete" tone="danger" pending={remove.isPending} onConfirm={confirm} onClose={onClose}>
      <p>
        <strong>{template.label}</strong> will no longer be available to send from Inquiry. The template itself stays
        approved in Meta.
      </p>
    </ConfirmDialog>
  );
}
