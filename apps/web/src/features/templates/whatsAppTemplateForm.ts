import type { NewWhatsAppTemplate } from "./api";

/** Rules from internal/httpapi/templates.go. */
export const TEMPLATE_NAME_PATTERN = /^[a-z0-9_]{1,128}$/;
export const TEMPLATE_LOCALE_PATTERN = /^[a-z]{2,3}_[A-Z]{2}$/;
export const LABEL_LIMIT = 120;
export const MAX_BODY_VARIABLES = 20;

export interface WhatsAppTemplateDraft {
  account_id: string;
  label: string;
  provider_template_name: string;
  language: string;
  /** Kept as typed so a half-entered number is not coerced. */
  body_parameter_count: string;
}

export type WhatsAppTemplateErrors = Partial<Record<keyof WhatsAppTemplateDraft, string>>;

export function emptyWhatsAppTemplate(accountId: string): WhatsAppTemplateDraft {
  return { account_id: accountId, label: "", provider_template_name: "", language: "en_US", body_parameter_count: "0" };
}

const encoder = new TextEncoder();

export function parseVariableCount(value: string): number | null {
  if (!/^\d+$/.test(value.trim())) return null;
  const count = Number(value);
  return count <= MAX_BODY_VARIABLES ? count : null;
}

export function validateWhatsAppTemplate(draft: WhatsAppTemplateDraft): WhatsAppTemplateErrors {
  const errors: WhatsAppTemplateErrors = {};
  const label = draft.label.trim();
  if (!draft.account_id) errors.account_id = "Choose the WhatsApp number this template was approved for.";
  // The server measures the label in UTF-8 bytes.
  if (!label) errors.label = "Give the template a name your team will recognise.";
  else if (encoder.encode(label).length > LABEL_LIMIT) errors.label = `Use at most ${LABEL_LIMIT} characters.`;
  if (!TEMPLATE_NAME_PATTERN.test(draft.provider_template_name.trim())) {
    errors.provider_template_name = "Use the exact name from Meta: lowercase letters, numbers and underscores, up to 128 characters.";
  }
  if (!TEMPLATE_LOCALE_PATTERN.test(draft.language.trim())) errors.language = "Use a locale code such as en_US or pt_BR.";
  if (parseVariableCount(draft.body_parameter_count) === null) errors.body_parameter_count = `Enter a whole number from 0 to ${MAX_BODY_VARIABLES}.`;
  return errors;
}

export function toWhatsAppTemplateInput(draft: WhatsAppTemplateDraft): NewWhatsAppTemplate {
  return {
    account_id: draft.account_id,
    label: draft.label.trim(),
    provider_template_name: draft.provider_template_name.trim(),
    language: draft.language.trim(),
    body_parameter_count: parseVariableCount(draft.body_parameter_count) ?? 0,
  };
}
