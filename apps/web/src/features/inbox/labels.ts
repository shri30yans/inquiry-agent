import type { ConversationStatus, SettableStatus } from "./api";
import type { StatusFilter } from "./filters";

export const statusLabels: Record<ConversationStatus, string> = {
  open: "Open", waiting_customer: "Waiting for customer", pending_approval: "Pending approval",
  needs_attention: "Needs attention", resolved: "Resolved", archived: "Archived",
};

export const statusTabs: readonly { value: StatusFilter; label: string }[] = [
  { value: "all", label: "All" }, { value: "open", label: "Open" },
  { value: "pending_approval", label: "Awaiting approval" }, { value: "needs_attention", label: "Needs attention" },
  { value: "waiting_customer", label: "Waiting" },
  { value: "resolved", label: "Resolved" }, { value: "archived", label: "Archived" },
];

export const settableStatuses: readonly SettableStatus[] = ["open", "waiting_customer", "needs_attention", "resolved", "archived"];

export function emptyListTitle(status: StatusFilter, refined: boolean): string {
  if (refined) return "No conversations match these filters";
  if (status === "all") return "No conversations yet";
  return `No ${statusLabels[status].toLowerCase()} conversations`;
}
