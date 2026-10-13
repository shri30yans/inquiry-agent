import type { NewEmailReplyTemplate } from "./api";

/** Limits from internal/httpapi/email_reply_templates.go, counted in characters (code points). */
export const EMAIL_REPLY_LIMITS = { label: 120, subject: 998, body: 10000 } as const;

export type EmailReplyErrors = Partial<Record<keyof NewEmailReplyTemplate, string>>;

export const emptyEmailReply: NewEmailReplyTemplate = { label: "", subject: "", body_text: "" };

export function characterCount(value: string): number {
  return Array.from(value).length;
}

export function validateEmailReply(draft: NewEmailReplyTemplate): EmailReplyErrors {
  const errors: EmailReplyErrors = {};
  const label = draft.label.trim();
  if (!label) errors.label = "Give the reply a name your team will recognise.";
  else if (characterCount(label) > EMAIL_REPLY_LIMITS.label) errors.label = `Use at most ${EMAIL_REPLY_LIMITS.label} characters.`;
  if (characterCount(draft.subject.trim()) > EMAIL_REPLY_LIMITS.subject) errors.subject = `Use at most ${EMAIL_REPLY_LIMITS.subject} characters.`;
  if (!draft.body_text.trim()) errors.body_text = "Write the reply text.";
  else if (characterCount(draft.body_text) > EMAIL_REPLY_LIMITS.body) errors.body_text = `Use at most ${EMAIL_REPLY_LIMITS.body} characters.`;
  return errors;
}

export function toEmailReplyInput(draft: NewEmailReplyTemplate): NewEmailReplyTemplate {
  return { label: draft.label.trim(), subject: draft.subject.trim(), body_text: draft.body_text };
}
