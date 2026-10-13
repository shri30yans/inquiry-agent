import { useState, type SubmitEvent } from "react";
import { Button } from "@/shared/ui/Button";
import { TextField } from "@/shared/ui/Field";
import { errorText } from "@/shared/ui/States";
import { useToast } from "@/shared/ui/Toast";
import { useRejectDraft } from "../queries";
import forms from "../forms.module.css";

export const REJECT_REASON_MAX_LENGTH = 1000;

interface RejectDraftFormProps {
  draftId: string;
  onCancel: () => void;
}

/** Records why a suggestion was not used; the reason is required by the API. */
export function RejectDraftForm({ draftId, onCancel }: RejectDraftFormProps) {
  const reject = useRejectDraft();
  const toast = useToast();
  const [reason, setReason] = useState("");
  const [problem, setProblem] = useState<string>();

  function submit(event: SubmitEvent) {
    event.preventDefault();
    const trimmed = reason.trim();
    if (!trimmed) {
      setProblem("Say why this suggestion is not right, so the team can improve it.");
      return;
    }
    reject.mutate(
      { draftId, reason: trimmed },
      {
        onSuccess: () => {
          toast.success("Suggestion rejected");
        },
      },
    );
  }

  return (
    <form className={forms.compact} onSubmit={submit} noValidate>
      <TextField
        label="Why reject this suggestion?"
        value={reason}
        maxLength={REJECT_REASON_MAX_LENGTH}
        autoFocus
        error={problem ?? (reject.error ? errorText(reject.error) : undefined)}
        onChange={(event) => {
          setReason(event.target.value);
          setProblem(undefined);
        }}
      />
      <div className={forms.actions}>
        <Button size="sm" variant="ghost" onClick={onCancel}>
          Cancel
        </Button>
        <Button type="submit" size="sm" variant="danger" pending={reject.isPending}>
          Reject suggestion
        </Button>
      </div>
    </form>
  );
}
