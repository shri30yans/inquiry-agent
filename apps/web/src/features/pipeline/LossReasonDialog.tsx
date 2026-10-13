import { useState, type SubmitEvent } from "react";
import { Button } from "@/shared/ui/Button";
import { Dialog } from "@/shared/ui/Dialog";
import { TextAreaField } from "@/shared/ui/Field";
import type { Lead } from "./api";
import styles from "./forms.module.css";

interface LossReasonDialogProps {
  lead: Lead;
  onConfirm: (reason: string) => void;
  onCancel: () => void;
}

const FORM_ID = "loss-reason-form";

/** Moving a lead to Lost requires a reason; the API rejects the move without one. */
export function LossReasonDialog({ lead, onConfirm, onCancel }: LossReasonDialogProps) {
  const [reason, setReason] = useState(lead.loss_reason);
  const [error, setError] = useState("");

  const submit = (event: SubmitEvent<HTMLFormElement>) => {
    event.preventDefault();
    const trimmed = reason.trim();
    if (!trimmed) {
      setError("Add a reason before marking this lead lost.");
      return;
    }
    onConfirm(trimmed);
  };

  return (
    <Dialog
      open
      title="Mark lead lost"
      description={`Record why “${lead.title}” was lost so the team can learn from it.`}
      onClose={onCancel}
      footer={
        <>
          <Button onClick={onCancel}>Cancel</Button>
          <Button variant="primary" type="submit" form={FORM_ID}>
            Mark lost
          </Button>
        </>
      }
    >
      <form id={FORM_ID} className={styles.form} onSubmit={submit} noValidate>
        <TextAreaField
          label="Why was this opportunity lost?"
          value={reason}
          maxLength={500}
          rows={3}
          required
          autoFocus
          error={error || undefined}
          onChange={(event) => {
            setReason(event.target.value);
          }}
        />
      </form>
    </Dialog>
  );
}
