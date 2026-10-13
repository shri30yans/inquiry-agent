import type { Lead, LeadStage, LeadUpdate, NewLead } from "./api";
import { currencyDigits, parseMajorInput, toMajorInput } from "./money";

/** The lead dialog's editable state. Every field is the text shown in its control. */
export interface LeadDraft {
  title: string;
  contact_name: string;
  contact_email: string;
  company: string;
  owner_user_id: string;
  stage: LeadStage;
  value: string;
  currency: string;
  next_step: string;
  /** A datetime-local value in the browser's time zone, or "". */
  follow_up_at: string;
  loss_reason: string;
  conversation_id: string;
}

export type LeadDraftErrors = Partial<Record<keyof LeadDraft, string>>;

export const DEFAULT_CURRENCY = "USD";
const EMAIL = /^[^\s@]+@[^\s@]+$/;
const CURRENCY = /^[A-Z]{3}$/;

export function emptyDraft(stage: LeadStage = "new"): LeadDraft {
  return {
    title: "",
    contact_name: "",
    contact_email: "",
    company: "",
    owner_user_id: "",
    stage,
    value: "",
    currency: DEFAULT_CURRENCY,
    next_step: "",
    follow_up_at: "",
    loss_reason: "",
    conversation_id: "",
  };
}

export function draftFromLead(lead: Lead): LeadDraft {
  return {
    title: lead.title,
    contact_name: lead.contact_name,
    contact_email: lead.contact_email,
    company: lead.company,
    owner_user_id: lead.owner_user_id ?? "",
    stage: lead.stage,
    value: lead.value_minor === null ? "" : toMajorInput(lead.value_minor, lead.currency),
    currency: lead.currency,
    next_step: lead.next_step,
    follow_up_at: toLocalInput(lead.follow_up_at),
    loss_reason: lead.loss_reason,
    conversation_id: lead.conversation_id ?? "",
  };
}

export function validateDraft(draft: LeadDraft): LeadDraftErrors {
  const errors: LeadDraftErrors = {};
  const currency = normalizeCurrency(draft.currency);
  if (!draft.title.trim()) errors.title = "Add a title for this opportunity.";
  if (draft.contact_email.trim() && !EMAIL.test(draft.contact_email.trim())) errors.contact_email = "Enter a valid email address.";
  if (!CURRENCY.test(currency)) {
    errors.currency = "Use a three-letter currency code such as USD.";
  } else if (parseMajorInput(draft.value, currency) === undefined) {
    const digits = currencyDigits(currency);
    errors.value = digits > 0 ? `Enter an amount of 0 or more with up to ${digits} decimal places.` : "Enter a whole amount of 0 or more.";
  }
  if (draft.stage === "lost" && !draft.loss_reason.trim()) errors.loss_reason = "Add a reason before marking this lead lost.";
  return errors;
}

/** Builds the create request. Call only with a draft that passed validation. */
export function toNewLead(draft: LeadDraft): NewLead {
  const currency = normalizeCurrency(draft.currency);
  return {
    title: draft.title.trim(),
    contact_name: draft.contact_name.trim(),
    contact_email: draft.contact_email.trim(),
    company: draft.company.trim(),
    value_minor: parseMajorInput(draft.value, currency) ?? null,
    currency,
    owner_user_id: draft.owner_user_id,
    conversation_id: draft.conversation_id,
    stage: draft.stage,
    next_step: draft.next_step.trim(),
    follow_up_at: fromLocalInput(draft.follow_up_at),
    loss_reason: draft.stage === "lost" ? draft.loss_reason.trim() : "",
  };
}

/**
 * Builds a patch containing only what changed, so the lead's activity record
 * lists real edits. Returns null when nothing changed.
 */
export function toLeadUpdate(lead: Lead, draft: LeadDraft): LeadUpdate | null {
  const update: LeadUpdate = {};
  const text = ["title", "contact_name", "contact_email", "company", "next_step"] as const;
  for (const field of text) {
    const value = draft[field].trim();
    if (value !== lead[field]) update[field] = value;
  }
  if (draft.stage !== lead.stage) update.stage = draft.stage;
  if (draft.owner_user_id !== (lead.owner_user_id ?? "")) update.owner_user_id = draft.owner_user_id;
  if (draft.stage === "lost" && draft.loss_reason.trim() !== lead.loss_reason) update.loss_reason = draft.loss_reason.trim();

  const currency = normalizeCurrency(draft.currency);
  if (currency !== lead.currency) update.currency = currency;
  const value = parseMajorInput(draft.value, currency) ?? null;
  if (value === null && lead.value_minor !== null) update.clear_value = true;
  if (value !== null && value !== lead.value_minor) update.value_minor = value;

  if (draft.follow_up_at !== toLocalInput(lead.follow_up_at)) {
    const followUp = fromLocalInput(draft.follow_up_at);
    if (followUp) update.follow_up_at = followUp;
    else update.clear_follow_up = true;
  }

  if (Object.keys(update).length === 0) return null;
  return { ...update, expected_updated_at: lead.updated_at };
}

export function normalizeCurrency(value: string): string {
  return value.trim().toUpperCase();
}

/** Converts an ISO timestamp to a datetime-local value in the local time zone. */
export function toLocalInput(iso: string | null): string {
  if (!iso) return "";
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return "";
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T${pad(date.getHours())}:${pad(date.getMinutes())}`;
}

/** Converts a datetime-local value (local time) to an ISO timestamp, or null when empty. */
export function fromLocalInput(value: string): string | null {
  if (!value) return null;
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? null : date.toISOString();
}
