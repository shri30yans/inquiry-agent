import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { inWorkspace, request } from "@/shared/api/client";
import { useWorkspace } from "@/features/session/workspace";

/** A Meta-approved WhatsApp template registered for one WhatsApp account. */
export interface WhatsAppTemplate {
  id: string;
  account_id: string;
  account_name: string;
  account_address: string;
  label: string;
  provider_template_name: string;
  language: string;
  body_parameter_count: number;
}

export interface NewWhatsAppTemplate {
  account_id: string;
  label: string;
  provider_template_name: string;
  language: string;
  body_parameter_count: number;
}

/** A reusable email reply snippet. */
export interface EmailReplyTemplate {
  id: string;
  label: string;
  subject: string;
  body_text: string;
}

export type NewEmailReplyTemplate = Omit<EmailReplyTemplate, "id">;

export const templateKeys = {
  whatsapp: (workspaceId: string) => ["templates", "whatsapp", workspaceId] as const,
  email: (workspaceId: string) => ["templates", "email", workspaceId] as const,
};

export function listWhatsAppTemplates(workspaceId: string): Promise<WhatsAppTemplate[]> {
  return request<WhatsAppTemplate[]>("/templates", { query: inWorkspace(workspaceId) });
}

export function createWhatsAppTemplate(workspaceId: string, template: NewWhatsAppTemplate): Promise<{ id: string }> {
  return request("/templates", { method: "POST", query: inWorkspace(workspaceId), body: template });
}

export function updateWhatsAppTemplate(workspaceId: string, id: string, template: NewWhatsAppTemplate): Promise<{ id: string }> {
  return request(`/templates/${encodeURIComponent(id)}`, { method: "PUT", query: inWorkspace(workspaceId), body: template });
}

export async function deleteWhatsAppTemplate(workspaceId: string, id: string): Promise<void> {
  await request(`/templates/${encodeURIComponent(id)}`, { method: "DELETE", query: inWorkspace(workspaceId) });
}

export function listEmailReplyTemplates(workspaceId: string): Promise<EmailReplyTemplate[]> {
  return request<EmailReplyTemplate[]>("/email-reply-templates", { query: inWorkspace(workspaceId) });
}

export function createEmailReplyTemplate(workspaceId: string, template: NewEmailReplyTemplate): Promise<{ id: string }> {
  return request("/email-reply-templates", { method: "POST", query: inWorkspace(workspaceId), body: template });
}

export async function updateEmailReplyTemplate(workspaceId: string, id: string, template: NewEmailReplyTemplate): Promise<void> {
  await request(`/email-reply-templates/${encodeURIComponent(id)}`, { method: "PUT", query: inWorkspace(workspaceId), body: template });
}

export async function deleteEmailReplyTemplate(workspaceId: string, id: string): Promise<void> {
  await request(`/email-reply-templates/${encodeURIComponent(id)}`, { method: "DELETE", query: inWorkspace(workspaceId) });
}

export function useWhatsAppTemplates() {
  const { id } = useWorkspace();
  return useQuery({ queryKey: templateKeys.whatsapp(id), queryFn: () => listWhatsAppTemplates(id) });
}

export function useEmailReplyTemplates() {
  const { id } = useWorkspace();
  return useQuery({ queryKey: templateKeys.email(id), queryFn: () => listEmailReplyTemplates(id) });
}

export function useCreateWhatsAppTemplate() {
  const { id } = useWorkspace();
  const client = useQueryClient();
  return useMutation({
    mutationFn: (template: NewWhatsAppTemplate) => createWhatsAppTemplate(id, template),
    onSuccess: () => client.invalidateQueries({ queryKey: templateKeys.whatsapp(id) }),
  });
}

export function useUpdateWhatsAppTemplate() {
  const { id } = useWorkspace();
  const client = useQueryClient();
  return useMutation({
    mutationFn: ({ templateId, template }: { templateId: string; template: NewWhatsAppTemplate }) => updateWhatsAppTemplate(id, templateId, template),
    onSuccess: () => client.invalidateQueries({ queryKey: templateKeys.whatsapp(id) }),
  });
}

export function useDeleteWhatsAppTemplate() {
  const { id } = useWorkspace();
  const client = useQueryClient();
  return useMutation({
    mutationFn: (templateId: string) => deleteWhatsAppTemplate(id, templateId),
    onSuccess: () => client.invalidateQueries({ queryKey: templateKeys.whatsapp(id) }),
  });
}

export function useCreateEmailReplyTemplate() {
  const { id } = useWorkspace();
  const client = useQueryClient();
  return useMutation({
    mutationFn: (template: NewEmailReplyTemplate) => createEmailReplyTemplate(id, template),
    onSuccess: () => client.invalidateQueries({ queryKey: templateKeys.email(id) }),
  });
}

export function useUpdateEmailReplyTemplate() {
  const { id } = useWorkspace();
  const client = useQueryClient();
  return useMutation({
    mutationFn: ({ templateId, template }: { templateId: string; template: NewEmailReplyTemplate }) => updateEmailReplyTemplate(id, templateId, template),
    onSuccess: () => client.invalidateQueries({ queryKey: templateKeys.email(id) }),
  });
}

export function useDeleteEmailReplyTemplate() {
  const { id } = useWorkspace();
  const client = useQueryClient();
  return useMutation({
    mutationFn: (templateId: string) => deleteEmailReplyTemplate(id, templateId),
    onSuccess: () => client.invalidateQueries({ queryKey: templateKeys.email(id) }),
  });
}
