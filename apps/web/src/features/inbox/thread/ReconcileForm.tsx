import { useId, useState, type SubmitEvent } from "react";
import { AlertTriangle } from "lucide-react";
import { Button } from "@/shared/ui/Button";
import { TextAreaField } from "@/shared/ui/Field";
import { FormError } from "@/shared/ui/FormError";
import { errorText } from "@/shared/ui/States";
import { useToast } from "@/shared/ui/Toast";
import type { ReconcileRequest } from "../api";
import { useReconcileDelivery } from "../queries";
import forms from "../forms.module.css";
import styles from "./ReconcileForm.module.css";

export const RECONCILE_REASON_MAX_LENGTH = 1000;

type Outcome = ReconcileRequest["status"];

/** Mirrors the server's rule: an explicit outcome and a reason of 1 to 1000 characters. */
export function reconcileProblem(outcome: Outcome | "", reason: string): string | null {
  if (!outcome) return "Choose whether the message was delivered or failed.";
  const trimmed = reason.trim();
  if (!trimmed) return "Say how you confirmed the outcome.";
  if (trimmed.length > RECONCILE_REASON_MAX_LENGTH) return `Keep the reason under ${RECONCILE_REASON_MAX_LENGTH} characters.`;
  return null;
}

/**
 * Shown on an outbound message whose send timed out: the provider may or may
 * not have delivered it, so a person confirms the outcome before anyone retries.
 */
export function ReconcileForm({ messageId }: { messageId: string }) {
  const reconcile = useReconcileDelivery();
  const toast = useToast();
  const groupName = useId();
  const [outcome, setOutcome] = useState<Outcome | "">("");
  const [reason, setReason] = useState("");
  const [problem, setProblem] = useState<string | null>(null);

  function submit(event: SubmitEvent) {
    event.preventDefault();
    const issue = reconcileProblem(outcome, reason);
    setProblem(issue);
    if (issue || !outcome) return;
    reconcile.mutate(
      { messageId, outcome: { status: outcome, reason: reason.trim() } },
      {
        onSuccess: () => {
          toast.success(outcome === "delivered" ? "Recorded as delivered" : "Recorded as failed");
        },
      },
    );
  }

  return (
    <form className={styles.box} onSubmit={submit} noValidate>
      <p className={styles.title}>
        <AlertTriangle size={15} aria-hidden />
        Delivery outcome unknown
      </p>
      <p className={styles.explain}>
        The provider did not confirm this send. Check whether the customer received it (for email, look in the outbox’s Sent folder) and
        record the outcome before sending again.
      </p>
      <fieldset className={styles.choices}>
        <legend className={styles.legend}>What happened?</legend>
        {(["delivered", "failed"] as const).map((value) => (
          <label key={value} className={styles.choice}>
            <input
              type="radio"
              name={groupName}
              value={value}
              checked={outcome === value}
              onChange={() => {
                setOutcome(value);
              }}
            />
            {value === "delivered" ? "It was delivered" : "It was not delivered"}
          </label>
        ))}
      </fieldset>
      <TextAreaField
        label="How did you confirm this?"
        rows={2}
        maxLength={RECONCILE_REASON_MAX_LENGTH}
        value={reason}
        onChange={(event) => {
          setReason(event.target.value);
        }}
      />
      {problem ?? reconcile.error ? (
        <FormError>
          {problem ?? errorText(reconcile.error)}
        </FormError>
      ) : null}
      <div className={forms.actions}>
        <Button type="submit" size="sm" pending={reconcile.isPending}>
          Record outcome
        </Button>
      </div>
    </form>
  );
}
