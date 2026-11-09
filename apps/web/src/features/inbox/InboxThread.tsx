import { useState } from "react";
import { useConversation } from "./queries";
import type { AssistantDraft, ConversationMessage } from "./api";
import { ThreadToolbar } from "./ThreadToolbar";
import { ReplyComposer } from "./ReplyComposer";
import { TeamNotesPanel } from "./TeamNotesPanel";
import { DraftReview } from "./DraftReview";
import { WebsiteEmailReceipt } from "./WebsiteEmailReceipt";
import { ErrorState } from "@/shared/ui/error-state";
import { LoadingState } from "@/shared/ui/loading-state";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/shared/ui/tabs";

export function InboxThread({ conversationId, backHref, onShowCustomer, customerOpen, onToggleCustomer }: {
  conversationId: string; backHref: string; onShowCustomer: () => void; customerOpen: boolean; onToggleCustomer: () => void;
}) {
  const conversation = useConversation(conversationId);
  const [activeDraft, setActiveDraft] = useState<AssistantDraft>();
  if (conversation.isPending) return <div className="p-4"><LoadingState label="Opening conversation" /></div>;
  if (conversation.isError) return <div className="p-4"><ErrorState title="Conversation could not be opened" error={conversation.error} onRetry={() => { void conversation.refetch(); }} /></div>;
  const detail = conversation.data;

  return <div className="flex min-h-0 flex-1 flex-col">
    <ThreadToolbar conversation={detail} backHref={backHref} onShowCustomer={onShowCustomer} customerOpen={customerOpen} onToggleCustomer={onToggleCustomer} />
    {detail.human_takeover && <section className="mx-4 mt-3 rounded-xl border border-warning/20 bg-warning-muted/50 p-3" aria-label="Handoff summary"><h3 className="text-sm font-semibold text-warning-muted-foreground">Human takeover active</h3><p className="mt-1 text-sm">{detail.escalation_reason || "A teammate has taken over this conversation. AI replies are paused."}</p>{detail.escalation_due_at && <p className="mt-1 text-xs text-muted-foreground">Response due {new Date(detail.escalation_due_at).toLocaleString()}</p>}</section>}
    {detail.reopened && <p className="mx-3 mt-2 text-xs font-medium text-muted-foreground">Reopened by a new customer message</p>}
    {detail.channel === "website" && <WebsiteEmailReceipt conversationId={detail.id} />}
    <Tabs defaultValue="conversation" className="flex min-h-0 flex-1 flex-col">
      <TabsList className="mx-3 mt-3 w-fit"><TabsTrigger value="conversation">Conversation</TabsTrigger><TabsTrigger value="team">Team notes</TabsTrigger></TabsList>
      <TabsContent value="conversation" className="flex min-h-0 flex-1 flex-col overflow-hidden"><div className="min-h-0 flex-1 overflow-y-auto"><DraftReview drafts={detail.drafts} onUse={(draft) => { setActiveDraft(draft); }} /><MessageTimeline messages={detail.messages} /></div><ReplyComposer key={detail.id} conversation={detail} initialDraft={activeDraft ? { id: activeDraft.id, body: activeDraft.body_text } : undefined} /></TabsContent>
      <TabsContent value="team" className="flex min-h-0 flex-1 flex-col"><ActivityList activity={detail.activity} /><TeamNotesPanel conversationId={detail.id} active /></TabsContent>
    </Tabs>
  </div>;
}

function MessageTimeline({ messages }: { messages: ConversationMessage[] }) {
  return <ol className="grid content-start gap-5 px-5 py-5" aria-label="Conversation messages">{messages.map((message) => <li key={message.id} className={`max-w-[92%] sm:max-w-[84%] ${message.direction === "outbound" ? "ml-auto" : "mr-auto"}`}>
    <div className={`mb-1.5 flex flex-wrap items-baseline gap-x-2 text-[11px] text-muted-foreground ${message.direction === "outbound" ? "justify-end" : ""}`}><span className="font-semibold text-foreground">{message.from_name || (message.direction === "inbound" ? "Customer" : "Team")}</span>{message.ai_generated && <span className="text-ai-muted-foreground">AI assisted</span>}<time dateTime={message.sent_at}>{new Date(message.sent_at).toLocaleString()}</time></div>
    <div className={`rounded-2xl px-4 py-3 ${message.direction === "outbound" ? "rounded-br-md border border-primary/10 bg-primary/5" : "rounded-bl-md bg-muted/80"}`}>
      {message.subject && <p className="mb-2 font-medium">{message.subject}</p>}<p className="whitespace-pre-wrap break-words text-sm leading-6">{message.body_text}</p>
    {message.attachments?.length ? <ul className="mt-2 grid gap-1">{message.attachments.map((attachment) => <li key={attachment.id} className="text-xs text-muted-foreground">Attachment: {attachment.filename} · {attachment.status}</li>)}</ul> : null}
    {message.delivery_status && <p className="mt-2 text-xs text-muted-foreground">Delivery: {message.delivery_status}</p>}
    </div>
  </li>)}</ol>;
}

function ActivityList({ activity }: { activity: { kind: string; actor_name: string; created_at: string }[] }) {
  if (!activity.length) return null;
  return <details className="mx-4 mt-3 rounded-md border border-border px-3 py-2 text-sm"><summary className="cursor-pointer font-medium">Conversation activity</summary><ol className="mt-2 grid gap-2">{activity.map((item, index) => <li key={`${item.kind}-${item.created_at}-${index}`} className="text-muted-foreground">{item.kind.replaceAll("_", " ")}{item.actor_name ? ` · ${item.actor_name}` : ""} · {new Date(item.created_at).toLocaleString()}</li>)}</ol></details>;
}
