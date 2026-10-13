import { useId, useState, type SubmitEvent } from "react";
import { memberName, useMembers } from "@/features/members/api";
import { Button } from "@/shared/ui/Button";
import { Dialog } from "@/shared/ui/Dialog";
import { SelectField, TextAreaField, TextField } from "@/shared/ui/Field";
import { FormError } from "@/shared/ui/FormError";
import { errorText } from "@/shared/ui/States";
import { useToast } from "@/shared/ui/Toast";
import { useEscalateConversation } from "../queries";
import {
  emptyEscalation,
  ESCALATION_REASON_MAX_LENGTH,
  KEEP_ASSIGNEE,
  SLA_MAX_MINUTES,
  toEscalationRequest,
  validateEscalation,
  type EscalationErrors,
  type EscalationForm,
} from "./escalation";
import forms from "../forms.module.css";

interface EscalateDialogProps {
  conversationId: string;
  open: boolean;
  onClose: () => void;
}

export function EscalateDialog({ conversationId, open, onClose }: EscalateDialogProps) {
  const escalate = useEscalateConversation(conversationId);
  const formId = useId();
  function close() {
    escalate.reset();
    onClose();
  }
  return (
    <Dialog
      open={open}
      title="Escalate to a person"
      description="Moves the conversation to Needs attention and pauses AI drafts."
      onClose={close}
      footer={
        <>
          <Button onClick={close}>Cancel</Button>
          <Button type="submit" form={formId} variant="primary" pending={escalate.isPending}>
            Escalate
          </Button>
        </>
      }
    >
      {open ? <EscalateForm id={formId} escalate={escalate} onDone={close} /> : null}
    </Dialog>
  );
}

interface EscalateFormProps {
  id: string;
  escalate: ReturnType<typeof useEscalateConversation>;
  onDone: () => void;
}

/** Mounted only while the dialog is open, so every escalation starts from a blank form. */
function EscalateForm({ id, escalate, onDone }: EscalateFormProps) {
  const members = useMembers();
  const toast = useToast();
  const [form, setForm] = useState<EscalationForm>(emptyEscalation);
  const [errors, setErrors] = useState<EscalationErrors>({});

  function change(patch: Partial<EscalationForm>) {
    setForm((current) => ({ ...current, ...patch }));
  }

  function submit(event: SubmitEvent) {
    event.preventDefault();
    const found = validateEscalation(form);
    setErrors(found);
    if (Object.keys(found).length) return;
    escalate.mutate(toEscalationRequest(form), {
      onSuccess: () => {
        toast.success("Conversation escalated");
        onDone();
      },
    });
  }

  return (
    <form id={id} className={forms.form} onSubmit={submit} noValidate>
      <TextAreaField
        label="Why does this need a person?"
        rows={3}
        maxLength={ESCALATION_REASON_MAX_LENGTH}
        placeholder="Describe the issue or the next step"
        autoFocus
        value={form.reason}
        error={errors.reason}
        onChange={(event) => {
          change({ reason: event.target.value });
        }}
      />
      <SelectField
        label="Assign to"
        value={form.assignee}
        onChange={(event) => {
          change({ assignee: event.target.value });
        }}
      >
        <option value={KEEP_ASSIGNEE}>Keep current assignee</option>
        <option value="">Unassigned</option>
        {members.data?.map((member) => (
          <option key={member.id} value={member.id}>
            {memberName(member)}
          </option>
        ))}
      </SelectField>
      <TextField
        label="Response deadline (minutes)"
        type="number"
        inputMode="numeric"
        min={0}
        max={SLA_MAX_MINUTES}
        step={1}
        value={form.slaMinutes}
        error={errors.slaMinutes}
        hint="0 sets no deadline. If the deadline passes while unresolved, the assignee (or workspace admins) get an in-app notification."
        onChange={(event) => {
          change({ slaMinutes: event.target.value });
        }}
      />
      {escalate.error ? (
        <FormError>
          {errorText(escalate.error)}
        </FormError>
      ) : null}
    </form>
  );
}
