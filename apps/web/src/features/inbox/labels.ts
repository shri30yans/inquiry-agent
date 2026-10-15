import type { Tone } from "@/shared/ui/Badge";
import type { ChannelKind } from "@/features/channels/api";
import type { ConversationStatus, DeliveryStatus, SettableStatus } from "./api";
import type { StatusFilter } from "./filters";

export const statusLabels: Record<ConversationStatus, string> = {
  open: "Open",
  waiting_customer: "Waiting for customer",
  pending_approval: "Pending approval",
  needs_attention: "Needs attention",
  resolved: "Resolved",
  archived: "Archived",
};

export const statusTones: Record<ConversationStatus, Tone> = {
  open: "info",
  waiting_customer: "neutral",
  pending_approval: "warning",
  needs_attention: "warning",
  resolved: "success",
  archived: "neutral",
};

/** Status tabs above the list, in working order. */
export const statusTabs: readonly { value: StatusFilter; label: string }[] = [
  { value: "all", label: "All" },
  { value: "open", label: "Open" },
  { value: "needs_attention", label: "Needs attention" },
  { value: "waiting_customer", label: "Waiting" },
  { value: "resolved", label: "Resolved" },
  { value: "archived", label: "Archived" },
];

/** Statuses staff can move a conversation to. */
export const settableStatuses: readonly SettableStatus[] = ["open", "waiting_customer", "needs_attention", "resolved", "archived"];

export const channelLabels: Record<ChannelKind, string> = { email: "Email", whatsapp: "WhatsApp", website: "Website" };

export const deliveryLabels: Record<DeliveryStatus, string> = {
  queued: "Sending",
  submitted: "Submitted",
  accepted_by_provider: "Accepted by provider",
  delivered: "Delivered",
  read: "Read",
  bounced: "Bounced",
  failed: "Failed",
  unknown: "Delivery unknown",
};

export const deliveryTones: Record<DeliveryStatus, Tone> = {
  queued: "neutral",
  submitted: "neutral",
  accepted_by_provider: "info",
  delivered: "success",
  read: "success",
  bounced: "danger",
  failed: "danger",
  unknown: "warning",
};

/** Empty-list copy that names the filter the user is looking at. */
export function emptyListTitle(status: StatusFilter, refined: boolean): string {
  if (refined) return "No conversations match these filters";
  if (status === "all") return "No conversations yet";
  return `No ${statusLabels[status].toLowerCase()} conversations`;
}
