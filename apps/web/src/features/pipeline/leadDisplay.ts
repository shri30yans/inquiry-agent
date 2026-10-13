import type { Lead } from "./api";
import { isClosed } from "./stages";

/** Who the lead is with, from the most to the least specific detail available. */
export function contactLine(lead: Pick<Lead, "contact_name" | "company" | "contact_email">): string {
  return [lead.contact_name, lead.company].filter(Boolean).join(" · ") || lead.contact_email;
}

export interface FollowUp {
  date: string;
  /** An open lead whose follow-up time has passed. */
  overdue: boolean;
}

export function followUp(lead: Pick<Lead, "follow_up_at" | "stage">, now: Date = new Date()): FollowUp | null {
  if (!lead.follow_up_at) return null;
  const at = new Date(lead.follow_up_at);
  if (Number.isNaN(at.getTime())) return null;
  return {
    date: at.toLocaleDateString(undefined, { month: "short", day: "numeric" }),
    overdue: !isClosed(lead.stage) && at.getTime() < now.getTime(),
  };
}

export function conversationLabel(lead: Pick<Lead, "conversation_subject">): string {
  return lead.conversation_subject || "Linked conversation";
}
