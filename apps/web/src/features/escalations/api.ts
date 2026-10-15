import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { inWorkspace, request } from "@/shared/api/client";
import { visibleStatusPolling } from "@/shared/api/polling";
import { useWorkspace } from "@/features/session/workspace";

/** The two queue views accepted by GET /escalations. */
export type EscalationView = "active" | "history";

/** One escalation in the queue (escalationQueueItem in internal/httpapi/escalations_queue.go). */
export interface EscalationQueueItem {
  id: string;
  conversation_id: string;
  channel: string;
  subject: string;
  /** The conversation's current status, not the escalation's. */
  status: string;
  contact_name: string;
  contact_address: string;
  assignee_user_id: string | null;
  assignee_name: string;
  reason: string;
  /** Empty when the escalation was manual or came from an automation. */
  rule_name: string;
  created_at: string;
  sla_due_at: string | null;
}

/** A saved phrase rule (savedEscalationRule in internal/httpapi/escalation.go). */
export interface EscalationRule {
  id: string;
  name: string;
  match_text: string;
  assignee_user_id: string | null;
  assignee_name: string;
  priority: number;
  /** Zero means the rule sets no SLA. */
  sla_minutes: number;
  enabled: boolean;
}

/** Request body for POST /escalation-rules. An empty assignee keeps the current one. */
export interface NewEscalationRule {
  name: string;
  match_text: string;
  assignee_user_id: string;
  priority: number;
  sla_minutes: number;
}

export const escalationKeys = {
  queue: (workspaceId: string, view: EscalationView) => ["escalations", workspaceId, "queue", view] as const,
  rules: (workspaceId: string) => ["escalations", workspaceId, "rules"] as const,
};

export function listEscalations(workspaceId: string, view: EscalationView): Promise<EscalationQueueItem[]> {
  return request<EscalationQueueItem[]>("/escalations", { query: inWorkspace(workspaceId, { view }) });
}

export function listEscalationRules(workspaceId: string): Promise<EscalationRule[]> {
  return request<EscalationRule[]>("/escalation-rules", { query: inWorkspace(workspaceId) });
}

export function createEscalationRule(workspaceId: string, rule: NewEscalationRule): Promise<{ id: string }> {
  return request("/escalation-rules", { method: "POST", query: inWorkspace(workspaceId), body: rule });
}

export async function deleteEscalationRule(workspaceId: string, id: string): Promise<void> {
  await request(`/escalation-rules/${encodeURIComponent(id)}`, { method: "DELETE", query: inWorkspace(workspaceId) });
}

export function useEscalationQueue(view: EscalationView) {
  const { id } = useWorkspace();
  return useQuery({
    queryKey: escalationKeys.queue(id, view),
    queryFn: () => listEscalations(id, view),
    ...(view === "active" ? visibleStatusPolling : {}),
  });
}

export function useEscalationRules() {
  const { id } = useWorkspace();
  return useQuery({ queryKey: escalationKeys.rules(id), queryFn: () => listEscalationRules(id) });
}

export function useCreateEscalationRule() {
  const { id } = useWorkspace();
  const client = useQueryClient();
  return useMutation({
    mutationFn: (rule: NewEscalationRule) => createEscalationRule(id, rule),
    onSuccess: () => client.invalidateQueries({ queryKey: escalationKeys.rules(id) }),
  });
}

export function useDeleteEscalationRule() {
  const { id } = useWorkspace();
  const client = useQueryClient();
  return useMutation({
    mutationFn: (ruleId: string) => deleteEscalationRule(id, ruleId),
    onSuccess: () => client.invalidateQueries({ queryKey: escalationKeys.rules(id) }),
  });
}
