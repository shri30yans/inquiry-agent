import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { inWorkspace, request } from "@/shared/api/client";
import { useWorkspace } from "@/features/session/workspace";

export type KnowledgeKind = "faq" | "policy" | "pricing" | "product" | "service" | "hours" | "other";
export const KNOWLEDGE_KINDS: readonly KnowledgeKind[] = ["faq", "policy", "pricing", "product", "service", "hours", "other"];

export type KnowledgeStatus = "draft" | "published" | "needs_review" | "archived";

/**
 * One version of a fact. Versions of the same fact share a series; publishing
 * a version archives the previously published one.
 */
export interface KnowledgeItem {
  id: string;
  series_id: string;
  version: number;
  /** The version this one was created from, if any. */
  supersedes_id: string | null;
  kind: KnowledgeKind;
  title: string;
  body: string;
  source_label: string;
  source_url: string;
  tags: string[];
  status: KnowledgeStatus;
  approved_by: string | null;
  approved_at: string | null;
  expires_at: string | null;
  review_by: string | null;
  created_at: string;
  updated_at: string;
}

export interface KnowledgeList {
  /** Drafts first, then published, then archived; newest first within each. */
  items: KnowledgeItem[];
  can_manage: boolean;
}

export interface KnowledgeInput {
  kind: KnowledgeKind;
  title: string;
  body: string;
  source_label: string;
  source_url: string;
  tags: string[];
  expires_at: string | null;
  review_by?: string | null;
}

export interface UnansweredQuestion { id: string; conversation_id: string; text: string; repeats: number; created_at: string }

/** Creating from an existing version starts the next version of that fact. */
export interface NewKnowledge extends KnowledgeInput {
  supersedes_id?: string;
}

export const knowledgeKeys = {
  all: (workspaceId: string) => ["knowledge", workspaceId] as const,
  unanswered: (workspaceId: string) => ["knowledge-unanswered", workspaceId] as const,
};

const itemPath = (id: string, action?: string) => `/knowledge/${encodeURIComponent(id)}${action ? `/${action}` : ""}`;

export function listKnowledge(workspaceId: string): Promise<KnowledgeList> {
  return request<KnowledgeList>("/knowledge", { query: inWorkspace(workspaceId) });
}

export function createKnowledge(workspaceId: string, body: NewKnowledge): Promise<KnowledgeItem> {
  return request<KnowledgeItem>("/knowledge", { method: "POST", query: inWorkspace(workspaceId), body });
}

/** Only drafts can be edited. */
export function updateKnowledge(workspaceId: string, id: string, body: KnowledgeInput): Promise<KnowledgeItem> {
  return request<KnowledgeItem>(itemPath(id), { method: "PATCH", query: inWorkspace(workspaceId), body });
}

export function publishKnowledge(workspaceId: string, id: string): Promise<KnowledgeItem> {
  return request<KnowledgeItem>(itemPath(id, "publish"), { method: "POST", query: inWorkspace(workspaceId) });
}

export async function archiveKnowledge(workspaceId: string, id: string): Promise<void> {
  await request(itemPath(id, "archive"), { method: "POST", query: inWorkspace(workspaceId) });
}

export function useUnansweredQuestions() {
  const { id } = useWorkspace();
  return useQuery({ queryKey: knowledgeKeys.unanswered(id), queryFn: () => request<{ items: UnansweredQuestion[] }>("/knowledge/unanswered", { query: inWorkspace(id) }) });
}

export function useUnansweredActions() {
  const { id } = useWorkspace();
  const client = useQueryClient();
  const refresh = () => Promise.all([client.invalidateQueries({ queryKey: knowledgeKeys.all(id) }), client.invalidateQueries({ queryKey: knowledgeKeys.unanswered(id) })]);
  return {
    resolve: useMutation({ mutationFn: ({ questionId, answer }: { questionId: string; answer: string }) => request<KnowledgeItem>(`/knowledge/unanswered/${encodeURIComponent(questionId)}/resolve`, { method: "POST", query: inWorkspace(id), body: { answer } }), onSuccess: refresh }),
    dismiss: useMutation({ mutationFn: (questionId: string) => request(`/knowledge/unanswered/${encodeURIComponent(questionId)}/dismiss`, { method: "POST", query: inWorkspace(id) }), onSuccess: refresh }),
  };
}

export function useKnowledge() {
  const { id } = useWorkspace();
  return useQuery({ queryKey: knowledgeKeys.all(id), queryFn: () => listKnowledge(id) });
}

export function useKnowledgeMutations() {
  const { id } = useWorkspace();
  const client = useQueryClient();
  const onSuccess = () => client.invalidateQueries({ queryKey: knowledgeKeys.all(id) });
  return {
    create: useMutation({ mutationFn: (body: NewKnowledge) => createKnowledge(id, body), onSuccess }),
    update: useMutation({ mutationFn: ({ itemId, body }: { itemId: string; body: KnowledgeInput }) => updateKnowledge(id, itemId, body), onSuccess }),
    publish: useMutation({ mutationFn: (itemId: string) => publishKnowledge(id, itemId), onSuccess }),
    archive: useMutation({ mutationFn: (itemId: string) => archiveKnowledge(id, itemId), onSuccess }),
  };
}
