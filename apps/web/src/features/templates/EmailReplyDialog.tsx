import { useId, useState, type SyntheticEvent } from "react";
import { Button } from "@/shared/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/shared/ui/dialog";
import { Input } from "@/shared/ui/input";
import { Label } from "@/shared/ui/label";
import { Textarea } from "@/shared/ui/textarea";
import { errorMessage } from "./errorMessage";
import { toast } from "sonner";
import { useCreateEmailReplyTemplate, useUpdateEmailReplyTemplate, type EmailReplyTemplate, type NewEmailReplyTemplate } from "./api";
import { emptyEmailReply, toEmailReplyInput, validateEmailReply, type EmailReplyErrors } from "./emailReplyForm";

export function EmailReplyDialog({ reply, onClose }: { reply?: EmailReplyTemplate; onClose: () => void }) {
  const formId = useId();
  const create = useCreateEmailReplyTemplate();
  const updateSaved = useUpdateEmailReplyTemplate();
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
    const onError = (error: Error) => { setFailure(errorMessage(error)); };
    if (reply) {
      updateSaved.mutate({ templateId: reply.id, template: input }, { onSuccess, onError });
    } else {
      create.mutate(input, { onSuccess, onError });
    }
  };

  return (
    <Dialog open onOpenChange={(open) => { if (!open) onClose(); }}><DialogContent>
      <DialogHeader><DialogTitle>{reply ? "Edit email reply" : "New email reply"}</DialogTitle><DialogDescription>{reply ? "Changes apply to future uses of this saved reply. Teammates can still edit their copy before sending." : "Teammates can edit their copy before sending."}</DialogDescription></DialogHeader>
      <form id={formId} className="grid gap-4" onSubmit={submit} noValidate>
        <Field id={`${formId}-name`} label="Name" value={draft.label} onChange={(label) => { update({ label }); }} error={errors.label} placeholder="Opening hours" />
        <Field id={`${formId}-subject`} label="Subject" value={draft.subject} onChange={(subject) => { update({ subject }); }} error={errors.subject} hint="Optional." />
        <div className="grid gap-1.5"><Label htmlFor={`${formId}-body`}>Reply text</Label><Textarea id={`${formId}-body`} rows={8} value={draft.body_text} onChange={(event) => { update({ body_text: event.target.value }); }} aria-invalid={Boolean(errors.body_text)} />{errors.body_text ? <p className="text-xs text-destructive" role="alert">{errors.body_text}</p> : null}</div>
      </form>
      {failure ? <p className="text-sm text-destructive" role="alert">{failure}</p> : null}
      <DialogFooter><Button variant="outline" onClick={onClose}>Cancel</Button><Button type="submit" form={formId} disabled={create.isPending || updateSaved.isPending}>{reply ? "Save changes" : "Save reply"}</Button></DialogFooter>
    </DialogContent></Dialog>
  );
}

function Field({ id, label, value, onChange, error, hint, placeholder }: { id: string; label: string; value: string; onChange: (value: string) => void; error?: string; hint?: string; placeholder?: string }) {
  return <div className="grid gap-1.5"><Label htmlFor={id}>{label}</Label><Input id={id} value={value} onChange={(event) => { onChange(event.target.value); }} aria-invalid={Boolean(error)} placeholder={placeholder} />{error ? <p className="text-xs text-destructive" role="alert">{error}</p> : hint ? <p className="text-xs text-muted-foreground">{hint}</p> : null}</div>;
}
