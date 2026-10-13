import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { inWorkspace, request } from "@/shared/api/client";
import { useWorkspace } from "@/features/session/workspace";
import type { PeriodDays } from "./period";

/** analyticsResponse in internal/httpapi/contracts.go. */
export interface Analytics {
  period_days: number;
  conversations: ConversationStats;
  escalations: EscalationStats;
  drafts: DraftStats;
  leads: LeadStats;
}

export interface ConversationStats {
  /** Current counts, independent of the period. */
  active: number;
  open: number;
  needs_attention: number;
  unassigned: number;
  /** Counts within the period. */
  inbound_messages: number;
  inbound_by_channel: Record<string, number>;
  resolved: number;
  average_first_response_minutes: number | null;
  average_resolution_hours: number | null;
}

export interface EscalationStats {
  created: number;
  /** Escalations raised in the period whose SLA has passed while the conversation is still unresolved. */
  missed_slas: number;
}

export interface DraftStats {
  created: number;
  sent: number;
  edited: number;
  rejected: number;
  send_rate_percent: number | null;
}

export interface LeadStats {
  created: number;
  won: number;
  lost: number;
  win_rate_percent: number | null;
}

export const analyticsKeys = {
  period: (workspaceId: string, days: PeriodDays) => ["analytics", workspaceId, days] as const,
};

export function getAnalytics(workspaceId: string, days: PeriodDays): Promise<Analytics> {
  return request<Analytics>("/analytics", { query: inWorkspace(workspaceId, { days }) });
}

/** Keeps the previous period on screen while a new one loads, so switching does not flash. */
export function useAnalytics(days: PeriodDays) {
  const { id } = useWorkspace();
  return useQuery({ queryKey: analyticsKeys.period(id, days), queryFn: () => getAnalytics(id, days), placeholderData: keepPreviousData });
}
