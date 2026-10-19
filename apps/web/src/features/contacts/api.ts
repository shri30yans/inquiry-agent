import { keepPreviousData, useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { visibleStatusPolling } from "@/shared/api/polling";
import { inWorkspace, request, requestBlob } from "@/shared/api/client";
import { useWorkspace } from "@/features/session/workspace";
import { supabase } from "@/shared/api/supabase";
import { ApiError } from "@/shared/api/client";

export type JsonValue = string | number | boolean | null | JsonValue[] | { [key: string]: JsonValue };

/** Free-form contact attributes: a JSON object of at most 30 keys. */
export type CustomFields = Record<string, JsonValue>;

/** customer_identities.kind, channel and verified_by (migrations/0004_customers.sql). */
export type IdentityKind = "email" | "phone" | "provider_id" | "handle";
export type IdentityChannel = "email" | "whatsapp" | "website" | "manual" | "import" | "";
export type IdentityVerifier = "system" | "user" | "provider";

export type ConversationChannel = "email" | "whatsapp" | "website";
export type ConversationStatus = "open" | "waiting_customer" | "pending_approval" | "needs_attention" | "resolved" | "archived";

/** contactListItem in internal/httpapi/contacts.go. */
export interface ContactListItem {
  id: string;
  display_name: string;
  company: string;
  notes: string;
  tags: string[];
  custom_fields: CustomFields;
  lifecycle_stage: string;
  conversation_count: number;
  last_active_at: string | null;
  updated_at: string;
}

export interface ContactList {
  items: ContactListItem[];
  /** Whether this user may create and edit contacts (admins and owners). */
  can_manage: boolean;
  has_more: boolean;
}

export interface ContactFieldDefinition { id: string; name: string; type: "text" | "number" | "date" | "boolean" | "choice"; choices: string[] }
export interface ContactTimelineItem { id: string; kind: string; at: string; title: string; body?: string }
export interface ContactTimeline { items: ContactTimelineItem[]; next_cursor?: string }
export interface ContactImportResult { created: number; errors: { row: number; error: string }[] }

export interface ContactIdentity {
  kind: IdentityKind;
  value: string;
  channel: IdentityChannel;
  verified_by: IdentityVerifier;
}

export interface ContactConversation {
  id: string;
  channel: ConversationChannel;
  subject: string;
  status: ConversationStatus;
  last_message_at: string | null;
  preview: string;
}

/** contactDetailResponse in internal/httpapi/contacts.go. */
export interface ContactDetail {
  id: string;
  display_name: string;
  company: string;
  notes: string;
  tags: string[];
  custom_fields: CustomFields;
  lifecycle_stage: string;
  identities: ContactIdentity[];
  conversations: ContactConversation[];
  created_at: string;
  updated_at: string;
  can_manage: boolean;
}

/**
 * contactInput. PATCH replaces every profile field; email and phone are only
 * read when creating, because identities are fixed after creation.
 */
export interface ContactInput {
  display_name: string;
  company: string;
  notes: string;
  tags: string[];
  custom_fields: CustomFields;
  email: string;
  phone: string;
}

export const contactKeys = {
  all: (workspaceId: string) => ["contacts", workspaceId] as const,
  list: (workspaceId: string, query: string) => ["contacts", workspaceId, "list", query] as const,
  detail: (workspaceId: string, id: string) => ["contacts", workspaceId, "detail", id] as const,
};

const CONTACT_PAGE_SIZE = 100;

export function listContacts(workspaceId: string, query: string, offset = 0): Promise<ContactList> {
  return request<ContactList>("/contacts", { query: inWorkspace(workspaceId, { q: query, limit: CONTACT_PAGE_SIZE, offset }) });
}

export function getContact(workspaceId: string, id: string): Promise<ContactDetail> {
  return request<ContactDetail>(`/contacts/${encodeURIComponent(id)}`, { query: inWorkspace(workspaceId) });
}

export function createContact(workspaceId: string, input: ContactInput): Promise<{ id: string }> {
  return request<{ id: string }>("/contacts", { method: "POST", query: inWorkspace(workspaceId), body: input });
}

export async function updateContact(workspaceId: string, id: string, input: ContactInput): Promise<void> {
  await request(`/contacts/${encodeURIComponent(id)}`, { method: "PATCH", query: inWorkspace(workspaceId), body: input });
}

export function listContactFields(workspaceId: string): Promise<{ items: ContactFieldDefinition[] }> {
  return request<{ items: ContactFieldDefinition[] }>("/contact-field-definitions", { query: inWorkspace(workspaceId) });
}

export function getContactTimeline(workspaceId: string, id: string, cursor = ""): Promise<ContactTimeline> {
  return request(`/contacts/${encodeURIComponent(id)}/timeline`, { query: inWorkspace(workspaceId, { limit: 50, cursor }) });
}

export function setContactLifecycle(workspaceId: string, id: string, stage: string): Promise<{ ok: boolean }> {
  return request(`/contacts/${encodeURIComponent(id)}/lifecycle`, { method: "POST", query: inWorkspace(workspaceId), body: { stage } });
}

export function mergeContact(workspaceId: string, sourceId: string, targetId: string, reason: string): Promise<{ ok: boolean }> {
  return request(`/contacts/${encodeURIComponent(sourceId)}/merge`, { method: "POST", query: inWorkspace(workspaceId), body: { target_contact_id: targetId, reason } });
}

export async function importContacts(workspaceId: string, csv: string, importId: string): Promise<ContactImportResult> {
  const { data } = await supabase.auth.getSession();
  const response = await fetch(`/api/contacts/import?org=${encodeURIComponent(workspaceId)}&import_id=${encodeURIComponent(importId)}`, {
    method: "POST", credentials: "same-origin", headers: { "Content-Type": "text/csv", Accept: "application/json", ...(data.session ? { Authorization: `Bearer ${data.session.access_token}` } : {}) }, body: csv,
  });
  const payload = await response.json() as ContactImportResult | { error?: string };
  if (!response.ok) throw new ApiError(response.status, "error" in payload && payload.error ? payload.error : "The CSV import could not be completed.");
  return payload as ContactImportResult;
}

export function exportContacts(workspaceId: string): Promise<Blob> {
  return requestBlob("/contacts/export", { query: inWorkspace(workspaceId) });
}

export function useContacts(query: string) {
  const { id } = useWorkspace();
  const result = useInfiniteQuery({
    queryKey: contactKeys.list(id, query),
    initialPageParam: 0,
    queryFn: ({ pageParam }) => listContacts(id, query, pageParam),
    getNextPageParam: (lastPage, pages) => lastPage.has_more ? pages.length * CONTACT_PAGE_SIZE : undefined,
    placeholderData: keepPreviousData,
  });
  const pages = result.data?.pages;
  const data: ContactList | undefined = pages ? {
    items: pages.flatMap((page) => page.items),
    can_manage: pages[0]?.can_manage ?? false,
    has_more: pages.at(-1)?.has_more ?? false,
  } : undefined;
  return { ...result, data };
}

export function useContact(contactId: string) {
  const { id } = useWorkspace();
  return useQuery({ queryKey: contactKeys.detail(id, contactId), queryFn: () => getContact(id, contactId), enabled: contactId !== "", ...visibleStatusPolling });
}

export function useCreateContact() {
  const { id } = useWorkspace();
  const client = useQueryClient();
  return useMutation({
    mutationFn: (input: ContactInput) => createContact(id, input),
    onSuccess: () => client.invalidateQueries({ queryKey: contactKeys.all(id) }),
  });
}

export function useUpdateContact(contactId: string) {
  const { id } = useWorkspace();
  const client = useQueryClient();
  return useMutation({
    mutationFn: (input: ContactInput) => updateContact(id, contactId, input),
    onSuccess: () => client.invalidateQueries({ queryKey: contactKeys.all(id) }),
  });
}
