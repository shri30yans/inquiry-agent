import type { EscalationRequest } from "../api";

export const ESCALATION_REASON_MAX_LENGTH = 500;
export const SLA_MAX_MINUTES = 10080;

/** "keep" leaves the current assignee; "" unassigns; anything else is a member id. */
export const KEEP_ASSIGNEE = "keep";

export interface EscalationForm {
  reason: string;
  assignee: string;
  slaMinutes: string;
}

export const emptyEscalation: EscalationForm = { reason: "", assignee: KEEP_ASSIGNEE, slaMinutes: "0" };

export type EscalationErrors = Partial<Record<"reason" | "slaMinutes", string>>;

/** Mirrors the server's validation so mistakes are caught before the request. */
export function validateEscalation(form: EscalationForm): EscalationErrors {
  const errors: EscalationErrors = {};
  const reason = form.reason.trim();
  if (!reason) errors.reason = "Say why this conversation needs a person.";
  else if (reason.length > ESCALATION_REASON_MAX_LENGTH) errors.reason = `Keep the reason under ${ESCALATION_REASON_MAX_LENGTH} characters.`;
  const minutes = Number(form.slaMinutes);
  if (form.slaMinutes.trim() === "" || !Number.isInteger(minutes) || minutes < 0 || minutes > SLA_MAX_MINUTES) {
    errors.slaMinutes = `Enter whole minutes from 0 to ${SLA_MAX_MINUTES} (7 days).`;
  }
  return errors;
}

export function toEscalationRequest(form: EscalationForm): EscalationRequest {
  return {
    reason: form.reason.trim(),
    assignee_user_id: form.assignee === KEEP_ASSIGNEE ? null : form.assignee,
    sla_minutes: Number(form.slaMinutes),
  };
}
