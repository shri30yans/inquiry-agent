import type { KnowledgeInput, KnowledgeItem, KnowledgeKind } from "./api";
import { z } from "zod";

/** Limits from saveKnowledgeInput.normalize in internal/httpapi/knowledge.go. */
export const KNOWLEDGE_LIMITS = { title: 200, body: 12000, sourceLabel: 160, sourceUrl: 2000, tags: 20, tag: 40 } as const;

/** The form's raw values; every field is text as typed. */
export interface KnowledgeFormValues {
  kind: KnowledgeKind;
  title: string;
  body: string;
  tags: string;
  source_label: string;
  source_url: string;
  /** A datetime-local value in the browser's time zone, or "". */
  expires_at: string;
  review_by: string;
}

export type KnowledgeFormErrors = Partial<Record<keyof KnowledgeFormValues, string>>;

export const EMPTY_FORM: KnowledgeFormValues = { kind: "faq", title: "", body: "", tags: "", source_label: "", source_url: "", expires_at: "", review_by: "" };

export function formFromItem(item: KnowledgeItem): KnowledgeFormValues {
  return {
    kind: item.kind,
    title: item.title,
    body: item.body,
    tags: item.tags.join(", "),
    source_label: item.source_label,
    source_url: item.source_url,
    expires_at: toLocalInput(item.expires_at),
    review_by: item.review_by?.slice(0, 10) ?? "",
  };
}

/** Splits comma-separated tags, dropping blanks and case-insensitive duplicates as the server does. */
export function parseTags(value: string): string[] {
  const seen = new Set<string>();
  const tags: string[] = [];
  for (const raw of value.split(",")) {
    const tag = raw.trim();
    if (!tag || seen.has(tag.toLowerCase())) continue;
    seen.add(tag.toLowerCase());
    tags.push(tag);
  }
  return tags;
}

export function validateForm(values: KnowledgeFormValues): KnowledgeFormErrors {
  const errors: KnowledgeFormErrors = {};
  const title = values.title.trim();
  const body = values.body.trim();
  if (!title) errors.title = "Give the fact a title.";
  else if (charCount(title) > KNOWLEDGE_LIMITS.title) errors.title = `Use ${KNOWLEDGE_LIMITS.title} characters or fewer.`;
  if (!body) errors.body = "Write the approved answer or fact.";
  else if (charCount(body) > KNOWLEDGE_LIMITS.body) errors.body = `Use ${KNOWLEDGE_LIMITS.body} characters or fewer.`;
  if (charCount(values.source_label.trim()) > KNOWLEDGE_LIMITS.sourceLabel) errors.source_label = `Use ${KNOWLEDGE_LIMITS.sourceLabel} characters or fewer.`;
  const url = values.source_url.trim();
  if (url && !isWebLink(url)) errors.source_url = "Enter a complete link starting with https:// or http://.";
  const tags = parseTags(values.tags);
  if (tags.length > KNOWLEDGE_LIMITS.tags) errors.tags = `Use no more than ${KNOWLEDGE_LIMITS.tags} tags.`;
  else if (tags.some((tag) => charCount(tag) > KNOWLEDGE_LIMITS.tag)) errors.tags = `Keep each tag to ${KNOWLEDGE_LIMITS.tag} characters or fewer.`;
  if (values.expires_at && Number.isNaN(new Date(values.expires_at).getTime())) errors.expires_at = "Enter a valid date and time.";
  if (values.review_by && Number.isNaN(new Date(values.review_by).getTime())) errors.review_by = "Enter a valid review date.";
  return errors;
}

export const knowledgeFormSchema = z.object({
  kind: z.enum(["faq", "policy", "pricing", "product", "service", "hours", "other"]),
  title: z.string(), body: z.string(), tags: z.string(), source_label: z.string(), source_url: z.string(), expires_at: z.string(), review_by: z.string(),
}).superRefine((values, context) => {
  const errors = validateForm(values);
  for (const [field, message] of Object.entries(errors)) if (message) context.addIssue({ code: "custom", path: [field], message });
});

export function toInput(values: KnowledgeFormValues): KnowledgeInput {
  return {
    kind: values.kind,
    title: values.title.trim(),
    body: values.body.trim(),
    tags: parseTags(values.tags),
    source_label: values.source_label.trim(),
    source_url: values.source_url.trim(),
    expires_at: values.expires_at ? new Date(values.expires_at).toISOString() : null,
    review_by: values.review_by ? new Date(`${values.review_by}T23:59:59`).toISOString() : null,
  };
}

/** Formats an ISO timestamp for a datetime-local input in the browser's time zone. */
export function toLocalInput(iso: string | null): string {
  if (!iso) return "";
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return "";
  const pad = (value: number) => String(value).padStart(2, "0");
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T${pad(date.getHours())}:${pad(date.getMinutes())}`;
}

function isWebLink(value: string): boolean {
  if (!URL.canParse(value)) return false;
  const url = new URL(value);
  return (url.protocol === "https:" || url.protocol === "http:") && url.hostname !== "";
}

function charCount(value: string): number {
  return Array.from(value).length;
}
