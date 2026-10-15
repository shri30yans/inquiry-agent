import { useId, useState, type SyntheticEvent } from "react";
import { Button } from "@/shared/ui/Button";
import { Dialog } from "@/shared/ui/Dialog";
import { TextAreaField, TextField } from "@/shared/ui/Field";
import { FormError } from "@/shared/ui/FormError";
import { errorText } from "@/shared/ui/States";
import { useToast } from "@/shared/ui/Toast";
import { useCreateEmailReplyTemplate, useUpdateEmailReplyTemplate, type EmailReplyTemplate, type NewEmailReplyTemplate } from "./api";
import { emptyEmailReply, toEmailReplyInput, validateEmailReply, type EmailReplyErrors } from "./emailReplyForm";
import styles from "./TemplateList.module.css";

export function EmailReplyDialog({ reply, onClose }: { reply?: EmailReplyTemplate; onClose: () => void }) {
  const formId = useId();
  const create = useCreateEmailReplyTemplate();
  const updateSaved = useUpdateEmailReplyTemplate();
  const toast = useToast();
  const [draft, setDraft] = useState<NewEmailReplyTemplate>(() => reply ? { label: reply.label, subject: reply.subject, body_text: reply.body_text } : emptyEmailReply);
  const [errors, setErrors] = useState<EmailReplyErrors>({});
  const [failure, setFailure] = useState<string>();
  const update = (values: Partial<NewEmailReplyTemplate>) => {
    setDraft((current) => ({ ...current, ...values }));
  };

  const submit = (event: SyntheticEvent) => {
    event.preventDefault();
    const nextErrors = validateEmailReply(draft);
    setErrors(nextErrors);
    if (Object.keys(nextErrors).length > 0) return;
    setFailure(undefined);
    const input = toEmailReplyInput(draft);
    const onSuccess = () => {
      toast.success(reply ? "Email reply updated" : "Email reply saved");
      onClose();
    };
    const onError = (error: Error) => { setFailure(errorText(error)); };
    if (reply) {
      updateSaved.mutate({ templateId: reply.id, template: input }, { onSuccess, onError });
    } else {
      create.mutate(input, { onSuccess, onError });
    }
  };

  return (
    <Dialog
      open
      title={reply ? "Edit email reply" : "New email reply"}
      description={reply ? "Changes apply to future uses of this saved reply. Teammates can still edit their copy before sending." : "Teammates can edit their copy before sending."}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>Cancel</Button>
          <Button type="submit" form={formId} variant="primary" pending={create.isPending || updateSaved.isPending}>{reply ? "Save changes" : "Save reply"}</Button>
        </>
      }
    >
      <form id={formId} className={styles.form} onSubmit={submit} noValidate>
        <TextField label="Name" value={draft.label} onChange={(event) => { update({ label: event.target.value }); }} error={errors.label} placeholder="Opening hours" required />
        <TextField label="Subject" value={draft.subject} onChange={(event) => { update({ subject: event.target.value }); }} error={errors.subject} hint="Optional." />
        <TextAreaField label="Reply text" rows={8} value={draft.body_text} onChange={(event) => { update({ body_text: event.target.value }); }} error={errors.body_text} required />
      </form>
      {failure ? <FormError>{failure}</FormError> : null}
    </Dialog>
  );
}
