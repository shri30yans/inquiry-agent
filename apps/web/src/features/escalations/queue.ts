import { dateTime, formatMinutes } from "@/shared/lib/format";
import type { EscalationQueueItem, EscalationView } from "./api";

/** Narrows the active queue on the client; the API itself only knows active and history. */
export type QueueFilter = "all" | "overdue" | "unassigned";

export const queueFilters: { value: QueueFilter; label: string }[] = [
  { value: "all", label: "All" },
  { value: "overdue", label: "Overdue SLA" },
  { value: "unassigned", label: "Unassigned" },
];

export function parseView(raw: string | null): EscalationView {
  return raw === "history" ? "history" : "active";
}

export function parseFilter(raw: string | null): QueueFilter {
  return raw === "overdue" || raw === "unassigned" ? raw : "all";
}

export type SlaState =
  | { kind: "none" }
  | { kind: "due"; minutes: number }
  | { kind: "overdue"; minutes: number }
  /** The conversation has left Needs attention, so its SLA no longer runs. */
  | { kind: "settled"; dueAt: string };

const MINUTE_MS = 60_000;

/** Where an escalation stands against its SLA at the given moment. */
export function slaState(item: Pick<EscalationQueueItem, "status" | "sla_due_at">, now: Date): SlaState {
  if (!item.sla_due_at) return { kind: "none" };
  if (item.status !== "needs_attention") return { kind: "settled", dueAt: item.sla_due_at };
  const remaining = new Date(item.sla_due_at).getTime() - now.getTime();
  const minutes = Math.abs(remaining) / MINUTE_MS;
  return remaining <= 0 ? { kind: "overdue", minutes } : { kind: "due", minutes };
}

export function slaLabel(state: SlaState): string {
  switch (state.kind) {
    case "none":
      return "No SLA";
    case "due":
      return `Due in ${formatMinutes(Math.max(1, state.minutes))}`;
    case "overdue":
      return `Overdue by ${formatMinutes(Math.max(1, state.minutes))}`;
    case "settled":
      return `SLA was ${dateTime(state.dueAt)}`;
  }
}

export interface QueueSummary {
  total: number;
  overdue: number;
  unassigned: number;
}

export function summarizeQueue(items: EscalationQueueItem[], now: Date): QueueSummary {
  return {
    total: items.length,
    overdue: items.filter((item) => isOverdue(item, now)).length,
    unassigned: items.filter((item) => !item.assignee_user_id).length,
  };
}

export function filterQueue(items: EscalationQueueItem[], filter: QueueFilter, now: Date): EscalationQueueItem[] {
  if (filter === "overdue") return items.filter((item) => isOverdue(item, now));
  if (filter === "unassigned") return items.filter((item) => !item.assignee_user_id);
  return items;
}

function isOverdue(item: EscalationQueueItem, now: Date): boolean {
  return slaState(item, now).kind === "overdue";
}

/** The best available name for the customer behind an escalation. */
export function contactLabel(item: Pick<EscalationQueueItem, "contact_name" | "contact_address" | "subject">): string {
  return item.contact_name || item.contact_address || item.subject || "Unknown contact";
}

/** Human label for a conversation status, as the inbox names them. */
export function statusLabel(status: string): string {
  const labels: Record<string, string> = {
    open: "Open",
    waiting_customer: "Waiting on customer",
    pending_approval: "Pending approval",
    needs_attention: "Needs attention",
    resolved: "Resolved",
    archived: "Archived",
  };
  return labels[status] ?? status;
}

export function channelLabel(channel: string): string {
  if (channel === "email") return "Email";
  if (channel === "whatsapp") return "WhatsApp";
  if (channel === "website") return "Website";
  return channel;
}
