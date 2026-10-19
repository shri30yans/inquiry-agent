import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { z } from "zod";
import { inWorkspace, requestValidated } from "@/shared/api/client";
import { useWorkspace } from "@/features/session/workspace";
import type { PeriodDays } from "./period";

const count = z.number().int().nonnegative();
const measurement = z.number().nonnegative();
const percentage = z.number().min(0).max(100).nullable();

/** Runtime contract for the JSON report returned by GET /analytics. */
export const analyticsSchema = z.object({
  period_days: count,
  conversations: z.object({
    active: count,
    open: count,
    needs_attention: count,
    unassigned: count,
    inbound_messages: count,
    inbound_by_channel: z.record(z.string(), count),
    resolved: count,
    average_first_response_minutes: measurement.nullable(),
    average_resolution_hours: measurement.nullable(),
  }),
  escalations: z.object({ created: count, missed_slas: count }),
  drafts: z.object({
    created: count,
    sent: count,
    edited: count,
    rejected: count,
    send_rate_percent: percentage,
  }),
  leads: z.object({ created: count, won: count, lost: count, win_rate_percent: percentage }),
  handled_by: z.object({
    known_answer: count,
    agent: count,
    teammate: count,
    handed_off: count,
    no_reply: count,
  }),
  handoffs: z.object({ count, median_reply_minutes: measurement.nullable() }),
  knowledge_gaps: z.object({ open: count, resolved: count }),
  outbound: z.object({ confirmed: count, failed: count, dead: count }),
  contact_capture: z.object({ shown: count, answered: count, skipped: count }),
  follow_up: z.object({ completed: count, missed: count }),
  channel_health: z.array(z.object({
    channel: z.string(),
    last_inbound_at: z.string().nullable(),
    failed_or_unknown: count,
  })),
});

export type Analytics = z.infer<typeof analyticsSchema>;

export const analyticsKeys = {
  period: (workspaceId: string, days: PeriodDays) => ["analytics", workspaceId, days] as const,
};

export function getAnalytics(workspaceId: string, days: PeriodDays): Promise<Analytics> {
  return requestValidated("/analytics", (payload) => analyticsSchema.parse(payload), {
    query: inWorkspace(workspaceId, { days }),
  });
}

/** Keeps the previous period on screen while a new one loads, so switching does not flash. */
export function useAnalytics(days: PeriodDays) {
  const { id } = useWorkspace();
  return useQuery({ queryKey: analyticsKeys.period(id, days), queryFn: () => getAnalytics(id, days), placeholderData: keepPreviousData });
}
