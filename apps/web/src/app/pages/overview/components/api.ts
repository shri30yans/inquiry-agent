import { useQuery } from "@tanstack/react-query";
import { inWorkspace, request } from "@/shared/api/client";
import { visibleStatusPolling } from "@/shared/api/polling";
import type { HandlingResponseMode } from "@/features/handling/api";
import { useWorkspace } from "@/features/session/workspace";

/**
 * Home reads several existing endpoints. Each type below lists only the fields
 * Home uses, with names and nullability exactly as the Go handlers return them.
 */

/** Subset of analyticsResponse (internal/httpapi/contracts.go). */
export interface HomeAnalytics {
  period_days: number;
  conversations: { active: number; open: number; needs_attention: number; unassigned: number };
  drafts: { created: number; sent: number; edited: number; rejected: number; send_rate_percent: number | null };
}

/** Subset of escalationQueueItem (internal/httpapi/escalations_queue.go). */
export interface AttentionItem {
  id: string;
  conversation_id: string;
  channel: string;
  subject: string;
  status: string;
  contact_name: string;
  contact_address: string;
  assignee_user_id: string | null;
  assignee_name: string;
  reason: string;
  created_at: string;
  sla_due_at: string | null;
}

/** handlingPolicyListResponse (internal/httpapi/handling_policies.go). */
export interface HandlingStatus {
  policies: { id: string; name: string; response_mode: HandlingResponseMode; escalation_rule_ids: string[] }[];
  configured: boolean;
  can_manage: boolean;
}

/** Subset of knowledgeListResponse and workflowListResponse: Home only needs each item's status. */
export interface StatusList {
  items: { id: string; status: string }[];
  can_manage: boolean;
}

/** Subset of savedEscalationRule (internal/httpapi/escalation.go). */
export interface RuleSummary {
  id: string;
  enabled: boolean;
}

/** workspaceHealth (internal/httpapi/health.go): things that failed and need a person now. */
export interface WorkspaceHealth {
  failed_automation_runs: { run_id: string; workflow_id: string; workflow_name: string; conversation_id: string | null; error: string; started_at: string }[];
  uncertain_replies: { message_id: string; conversation_id: string; sent_at: string }[];
  mailbox_sync_problems: { account_id: string; address: string; status: string; consecutive_failures: number; last_attempt_at: string | null; detail: string }[];
  drafts_not_generated: number;
}

/** Draft activity on Home covers the shortest range the analytics API offers. */
export const HOME_PERIOD_DAYS = 7;

export const homeKeys = {
  analytics: (workspaceId: string) => ["home", workspaceId, "analytics"] as const,
  attention: (workspaceId: string) => ["home", workspaceId, "attention"] as const,
  handlingPolicies: (workspaceId: string) => ["home", workspaceId, "handling-policies"] as const,
  knowledge: (workspaceId: string) => ["home", workspaceId, "knowledge"] as const,
  rules: (workspaceId: string) => ["home", workspaceId, "rules"] as const,
  automations: (workspaceId: string) => ["home", workspaceId, "automations"] as const,
  health: (workspaceId: string) => ["home", workspaceId, "health"] as const,
};

const get = <T>(path: string, workspaceId: string, query = {}) => request<T>(path, { query: inWorkspace(workspaceId, query) });

/** Home is a status board: always refetch on visit so it never shows yesterday's picture. */
function useHomeQuery<T>(key: readonly unknown[], fetcher: () => Promise<T>, poll = false) {
  return useQuery({ queryKey: key, queryFn: fetcher, staleTime: 0, ...(poll ? visibleStatusPolling : {}) });
}

export function useHomeAnalytics() {
  const { id } = useWorkspace();
  return useHomeQuery(homeKeys.analytics(id), () => get<HomeAnalytics>("/analytics", id, { days: HOME_PERIOD_DAYS }), true);
}

export function useAttentionQueue() {
  const { id } = useWorkspace();
  return useHomeQuery(homeKeys.attention(id), () => get<AttentionItem[]>("/escalations", id, { view: "active" }), true);
}

export function useHandlingStatus() {
  const { id } = useWorkspace();
  return useHomeQuery(homeKeys.handlingPolicies(id), () => get<HandlingStatus>("/handling-policies", id));
}

export function useKnowledgeStatus() {
  const { id } = useWorkspace();
  return useHomeQuery(homeKeys.knowledge(id), () => get<StatusList>("/knowledge", id));
}

export function useRuleSummaries() {
  const { id } = useWorkspace();
  return useHomeQuery(homeKeys.rules(id), () => get<RuleSummary[]>("/escalation-rules", id));
}

export function useAutomationStatus() {
  const { id } = useWorkspace();
  return useHomeQuery(homeKeys.automations(id), () => get<StatusList>("/workflows", id));
}

export function useWorkspaceHealth() {
  const { id } = useWorkspace();
  return useHomeQuery(homeKeys.health(id), () => get<WorkspaceHealth>("/workspace-health", id));
}
