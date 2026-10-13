import { useId, useState, type SyntheticEvent } from "react";
import { Button } from "@/shared/ui/Button";
import { Dialog } from "@/shared/ui/Dialog";
import { TextAreaField, TextField } from "@/shared/ui/Field";
import { FormError } from "@/shared/ui/FormError";
import { errorText } from "@/shared/ui/States";
import { useToast } from "@/shared/ui/Toast";
import { useCreateEmailReplyTemplate, type NewEmailReplyTemplate } from "./api";
import { emptyEmailReply, toEmailReplyInput, validateEmailReply, type EmailReplyErrors } from "./emailReplyForm";
import styles from "./TemplateList.module.css";

export function EmailReplyDialog({ onClose }: { onClose: () => void }) {
  const formId = useId();
  const create = useCreateEmailReplyTemplate();
  const toast = useToast();
  const [draft, setDraft] = useState(emptyEmailReply);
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
    create.mutate(toEmailReplyInput(draft), {
      onSuccess: () => {
        toast.success("Email reply saved");
        onClose();
      },
      onError: (error) => { setFailure(errorText(error)); },
    });
  };

  return (
    <Dialog
      open
      title="New email reply"
      description="Teammates can edit their copy before sending."
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>Cancel</Button>
          <Button type="submit" form={formId} variant="primary" pending={create.isPending}>Save reply</Button>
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
