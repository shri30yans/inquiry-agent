import { ChevronLeft, PanelRight, PanelRightClose } from "lucide-react";
import { Link } from "react-router";
import { useMembers, memberName } from "@/features/members/api";
import { Button } from "@/shared/ui/button";
import { Badge } from "@/shared/ui/badge";
import { initials } from "@/shared/lib/format";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/shared/ui/select";
import { useUpdateConversation } from "./queries";
import type { ConversationDetail, ConversationPriority, SettableStatus } from "./api";
import { settableStatuses, statusLabels } from "./labels";

const priorities = ["urgent", "high", "normal", "low"] as const satisfies readonly ConversationPriority[];

function isSettableStatus(value: string): value is SettableStatus {
  return settableStatuses.some((status) => status === value);
}

function isPriority(value: string): value is ConversationPriority {
  return priorities.some((priority) => priority === value);
}

export function ThreadToolbar({ conversation, backHref, customerOpen, onToggleCustomer, onShowCustomer }: {
  conversation: ConversationDetail; backHref: string; customerOpen: boolean; onToggleCustomer: () => void; onShowCustomer: () => void;
}) {
  const update = useUpdateConversation(conversation.id);
  const members = useMembers();
  const error = update.error instanceof Error ? update.error.message : "Conversation update failed.";

  return <header className="flex flex-wrap items-center justify-between gap-x-3 gap-y-2 border-b border-border bg-card px-4 py-3">
    <div className="flex min-w-0 items-center gap-2.5"><Button asChild variant="ghost" size="icon" className="md:hidden"><Link to={backHref} aria-label="Back to conversations"><ChevronLeft /></Link></Button><span className="grid size-9 shrink-0 place-items-center rounded-full bg-secondary text-xs font-semibold text-secondary-foreground" aria-hidden="true">{initials(conversation.contact?.display_name || conversation.subject || "Conversation")}</span><div className="min-w-0"><h2 className="truncate font-semibold">{conversation.contact?.display_name || conversation.subject || "Conversation"}</h2><p className="truncate text-xs capitalize text-muted-foreground">{conversation.channel}{conversation.reopened ? " · Reopened" : ""}{conversation.unread_count ? ` · ${conversation.unread_count} unread` : ""}</p></div></div>
    <div className="flex min-w-0 flex-wrap items-center justify-end gap-1.5">
      {conversation.status === "pending_approval" || conversation.status === "needs_attention" ? <Badge variant="secondary" className="h-7 gap-1.5 rounded-full bg-warning-muted px-2.5 text-warning-muted-foreground">{conversation.status === "pending_approval" ? "Needs human review" : "Needs attention"}</Badge> : null}
      <Select value={conversation.status === "pending_approval" ? "" : conversation.status} onValueChange={(status) => { if (isSettableStatus(status)) update.mutate({ status }); }}><SelectTrigger aria-label="Conversation status" className="h-8 w-auto min-w-28 border-0 bg-muted px-2.5 text-xs"><SelectValue placeholder={statusLabels[conversation.status]} /></SelectTrigger><SelectContent>{settableStatuses.map((status) => <SelectItem key={status} value={status}>{statusLabels[status]}</SelectItem>)}</SelectContent></Select>
      <Select value={conversation.priority} onValueChange={(priority) => { if (isPriority(priority)) update.mutate({ priority }); }}><SelectTrigger aria-label="Conversation priority" className="h-8 w-[92px] border-0 bg-muted px-2.5 text-xs"><SelectValue /></SelectTrigger><SelectContent>{priorities.map((priority) => <SelectItem key={priority} value={priority}>{priority}</SelectItem>)}</SelectContent></Select>
      <Select value={conversation.assignee_user_id ?? "unassigned"} onValueChange={(id) => { update.mutate({ assignee_user_id: id === "unassigned" ? "" : id }); }}><SelectTrigger id="conversation-assignee" aria-label="Assign conversation" className="hidden h-8 w-36 border-0 bg-muted px-2.5 text-xs sm:flex"><SelectValue placeholder="Assign" /></SelectTrigger><SelectContent><SelectItem value="unassigned">Unassigned</SelectItem>{members.data?.map((member) => <SelectItem key={member.id} value={member.id}>{memberName(member)}</SelectItem>)}</SelectContent></Select>
      <Button variant={conversation.human_takeover ? "secondary" : "outline"} size="sm" className="h-8 px-2.5 text-xs" disabled={update.isPending} onClick={() => { update.mutate({ human_takeover: !conversation.human_takeover }); }}>{conversation.human_takeover ? "Resume AI" : "Take over"}</Button>
      <Button variant="ghost" size="icon" className="hidden lg:inline-flex" aria-label={customerOpen ? "Collapse customer panel" : "Expand customer panel"} onClick={onToggleCustomer}>{customerOpen ? <PanelRightClose /> : <PanelRight />}</Button>
      <Button variant="outline" size="sm" className="lg:hidden" onClick={onShowCustomer}>Customer</Button>
    </div>
    {update.isError && <p role="alert" className="basis-full text-sm text-destructive">{error}</p>}
  </header>;
}
