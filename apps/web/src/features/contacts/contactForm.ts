import type { ContactDetail, ContactInput } from "./api";
import { runeLength } from "./runeLength";
import { fieldsFromRows, rowsFromFields, validateRows, type FieldRow } from "./customFields";

export interface ContactDraft {
  display_name: string;
  company: string;
  email: string;
  phone: string;
  /** Comma-separated tags as typed. */
  tags: string;
  notes: string;
  fields: FieldRow[];
}

export type ContactDraftErrors = Partial<Record<keyof ContactDraft, string>>;

const EMAIL = /^[^\s@]+@[^\s@]+$/;
/** The API's phonePattern: E.164 with a leading plus. */
const PHONE = /^\+[1-9][0-9]{7,14}$/;
const MAX_TAGS = 40;
const MAX_TAG_LENGTH = 40;

export function emptyContactDraft(): ContactDraft {
  return { display_name: "", company: "", email: "", phone: "", tags: "", notes: "", fields: [] };
}

export function draftFromContact(contact: ContactDetail): ContactDraft {
  return {
    display_name: contact.display_name,
    company: contact.company,
    email: contact.identities.find((identity) => identity.kind === "email")?.value ?? "",
    phone: contact.identities.find((identity) => identity.kind === "phone")?.value ?? "",
    tags: contact.tags.join(", "),
    notes: contact.notes,
    fields: rowsFromFields(contact.custom_fields),
  };
}

/** Splits typed tags on commas, dropping blanks and case-insensitive repeats as the API does. */
export function parseTags(text: string): string[] {
  const seen = new Set<string>();
  const tags: string[] = [];
  for (const raw of text.split(",")) {
    const tag = raw.trim();
    const key = tag.toLowerCase();
    if (tag && !seen.has(key)) {
      seen.add(key);
      tags.push(tag);
    }
  }
  return tags;
}

/** Identities are only validated when creating; they cannot be edited afterwards. */
export function validateContactDraft(draft: ContactDraft, creating: boolean): ContactDraftErrors {
  const errors: ContactDraftErrors = {};
  if (!draft.display_name.trim() && !draft.company.trim()) errors.display_name = "Add a name or a company.";
  if (creating && draft.email.trim() && !EMAIL.test(draft.email.trim())) errors.email = "Enter a valid email address.";
  if (creating && draft.phone.trim() && !PHONE.test(draft.phone.trim())) errors.phone = "Use international format, such as +14155552671.";
  const tags = parseTags(draft.tags);
  if (tags.length > MAX_TAGS) errors.tags = `A contact can have at most ${MAX_TAGS} tags.`;
  else if (tags.some((tag) => runeLength(tag) > MAX_TAG_LENGTH)) errors.tags = `Each tag must be ${MAX_TAG_LENGTH} characters or fewer.`;
  const fields = validateRows(draft.fields);
  if (fields) errors.fields = fields;
  return errors;
}

export function toContactInput(draft: ContactDraft, creating: boolean): ContactInput {
  return {
    display_name: draft.display_name.trim(),
    company: draft.company.trim(),
    notes: draft.notes.trim(),
    tags: parseTags(draft.tags),
    custom_fields: fieldsFromRows(draft.fields),
    email: creating ? draft.email.trim() : "",
    phone: creating ? draft.phone.trim() : "",
  };
}

/** The name to show for a contact, which may have only a company. */
export function contactName(contact: { display_name: string; company: string }): string {
  return contact.display_name || contact.company || "Unnamed contact";
}
