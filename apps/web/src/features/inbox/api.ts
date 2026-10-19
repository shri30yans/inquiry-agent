import { inWorkspace, request, requestBlob, type Query } from "@/shared/api/client";
import type { ChannelKind } from "@/shared/api/channelTypes";

/** Every status a conversation can hold (migrations/0005_inbox.sql). */
export type ConversationStatus = "open" | "waiting_customer" | "pending_approval" | "needs_attention" | "resolved" | "archived";

/** The statuses staff may set through PATCH /conversations/:id. */
export type SettableStatus = Exclude<ConversationStatus, "pending_approval">;

export type DeliveryStatus = "queued" | "submitted" | "accepted_by_provider" | "delivered" | "read" | "bounced" | "failed" | "unknown";

/** One row of GET /conversations (conversationSummary). */
export interface ConversationSummary {
  id: string;
  channel: ChannelKind;
  subject: string;
  status: ConversationStatus;
  unread_count: number;
  last_message_at: string | null;
  preview: string;
  contact_name: string;
  contact_address: string;
  assignee_user_id: string | null;
  assignee_name: string;
  priority: ConversationPriority;
  unread: boolean;
  reopened: boolean;
}

export type ConversationPriority = "low" | "normal" | "high" | "urgent";

export interface ConversationAttachment {
  id: string;
  filename: string;
  content_type: string;
  size_bytes: number;
  inline: boolean;
  status: "staged" | "sending" | "stored" | "failed" | "too_large";
}

export interface ConversationMessage {
  id: string;
  direction: "inbound" | "outbound";
  channel: ChannelKind;
  from_name: string;
  from: string;
  to: string[] | null;
  subject: string;
  body_text: string;
  body_html: string | null;
  template_name: string | null;
  /** Null for inbound messages; always set for outbound ones. */
  delivery_status: DeliveryStatus | null;
  reconcile_required: boolean;
  attachments: ConversationAttachment[] | null;
  sent_at: string;
  ai_generated: boolean;
}

/** A published knowledge fact the assistant cited (internal/assistant knowledgeFact). */
export interface KnowledgeFact {
  id: string;
  version: number;
  kind: string;
  title: string;
  body: string;
  source_label: string;
  source_url: string;
}

export interface AssistantDraft {
  source: "agent" | "agent_edited_by_human" | "known_answer";
  id: string;
  body_text: string;
  category: string | null;
  /** 0 to 1. */
  confidence: number | null;
  rationale: string;
  unanswered_questions: string[] | null;
  knowledge_context: KnowledgeFact[] | null;
  created_at: string;
}

/** GET /conversations/:id (conversationDetail). Reading it marks the conversation read. */
export interface ConversationDetail {
  id: string;
  account_id: string;
  channel: ChannelKind;
  /** True only while a WhatsApp free-text reply is permitted by the customer-service window. */
  whatsapp_service_window_open: boolean;
  subject: string;
  status: ConversationStatus;
  priority: ConversationPriority;
  reopened: boolean;
  unread_count: number;
  human_takeover: boolean;
  assignee_user_id: string | null;
  assignee_name: string;
  escalation_reason: string;
  escalation_due_at: string | null;
  /** The contact this conversation is linked to; null when none is linked yet. */
  contact: LinkedContact | null;
  messages: ConversationMessage[];
  drafts: AssistantDraft[];
  activity: ConversationActivity[];
}

export interface WebsiteEmailReceipt { state: "queued" | "sent" | "failed"; opted_in_at: string }

export interface ConversationActivity { kind: string; actor_name: string; details: Record<string, unknown>; created_at: string }

export interface LinkedContact {
  id: string;
  display_name: string;
  company: string;
}

/** PATCH body: omit a field to leave it unchanged; an empty assignee unassigns. */
export interface ConversationUpdate {
  status?: SettableStatus;
  assignee_user_id?: string;
  human_takeover?: boolean;
  priority?: ConversationPriority;
}

export interface ConversationUpdateResult {
  status: ConversationStatus;
  assignee_user_id: string | null;
}

/** What a reply says; the composer builds this and adds the request id when sending. */
export type ReplyContent = Omit<ReplyRequest, "client_request_id">;

export interface ReplyRequest {
  /** Generated once per reply so a repeated submission cannot send twice. */
  client_request_id: string;
  body: string;
  subject?: string;
  draft_id?: string;
  template_id?: string;
  template_parameters?: string[];
  attachment_ids?: string[];
}

/** 200 when the provider accepted the reply; 202 with a warning when the outcome needs attention. */
export interface DeliveryResponse {
  state: string;
  warning?: string;
}

export interface StagedAttachment {
  id: string;
  filename: string;
  content_type: string;
  size_bytes: number;
}

export interface ReconcileRequest {
  status: "delivered" | "failed";
  reason: string;
}

export interface EscalationRequest {
  reason: string;
  /** null keeps the current assignee, "" unassigns. */
  assignee_user_id: string | null;
  sla_minutes: number;
}

export interface EmailReplyTemplate { id: string; label: string; subject: string; body_text: string }

export function listEmailReplyTemplates(workspaceId: string): Promise<EmailReplyTemplate[]> {
  return request<EmailReplyTemplate[]>("/email-reply-templates", { query: inWorkspace(workspaceId) });
}

export const conversationKeys = {
  all: (workspaceId: string) => ["conversations", workspaceId] as const,
  lists: (workspaceId: string) => ["conversations", workspaceId, "list"] as const,
  list: (workspaceId: string, query: Query) => ["conversations", workspaceId, "list", query] as const,
  detail: (workspaceId: string, id: string) => ["conversations", workspaceId, "detail", id] as const,
};

function conversationPath(id: string, action = ""): string {
  return `/conversations/${encodeURIComponent(id)}${action ? `/${action}` : ""}`;
}

export function listConversations(workspaceId: string, query: Query, signal?: AbortSignal): Promise<ConversationSummary[]> {
  return request<ConversationSummary[]>("/conversations", { query: inWorkspace(workspaceId, query), ...(signal ? { signal } : {}) });
}

export function getConversation(workspaceId: string, id: string, signal?: AbortSignal): Promise<ConversationDetail> {
  return request<ConversationDetail>(conversationPath(id), { query: inWorkspace(workspaceId), ...(signal ? { signal } : {}) });
}

export function getWebsiteEmailReceipt(workspaceId: string, id: string, signal?: AbortSignal): Promise<{ receipt: WebsiteEmailReceipt | null }> {
  return request<{ receipt: WebsiteEmailReceipt | null }>(conversationPath(id, "website-email"), { query: inWorkspace(workspaceId), ...(signal ? { signal } : {}) });
}

export function updateConversation(workspaceId: string, id: string, update: ConversationUpdate): Promise<ConversationUpdateResult> {
  return request(conversationPath(id), { method: "PATCH", query: inWorkspace(workspaceId), body: update });
}

export function sendReply(workspaceId: string, id: string, reply: ReplyRequest): Promise<DeliveryResponse> {
  return request(conversationPath(id, "reply"), { method: "POST", query: inWorkspace(workspaceId), body: reply });
}

export function uploadAttachment(workspaceId: string, conversationId: string, file: File): Promise<StagedAttachment> {
  const form = new FormData();
  form.append("file", file);
  return request(conversationPath(conversationId, "attachments"), { method: "POST", query: inWorkspace(workspaceId), body: form });
}

export function escalateConversation(workspaceId: string, id: string, escalation: EscalationRequest): Promise<{ id: string; status: string }> {
  return request(conversationPath(id, "escalate"), { method: "POST", query: inWorkspace(workspaceId), body: escalation });
}

export function reconcileDelivery(workspaceId: string, messageId: string, outcome: ReconcileRequest): Promise<{ status: string }> {
  return request(`/messages/${encodeURIComponent(messageId)}/reconcile`, { method: "POST", query: inWorkspace(workspaceId), body: outcome });
}

export async function rejectDraft(workspaceId: string, draftId: string, reason: string): Promise<void> {
  await request(`/drafts/${encodeURIComponent(draftId)}/reject`, { method: "POST", query: inWorkspace(workspaceId), body: { reason } });
}

/** Fetches a message attachment with the same bearer authentication as other API calls. */
export function downloadAttachment(workspaceId: string, attachmentId: string): Promise<Blob> {
  return requestBlob(`/attachments/${encodeURIComponent(attachmentId)}`, { query: inWorkspace(workspaceId) });
}
