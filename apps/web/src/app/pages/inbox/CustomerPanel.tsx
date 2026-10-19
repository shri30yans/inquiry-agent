import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { Link } from "react-router";
import { useWorkspace, useAccountPath } from "@/features/session/workspace";
import { Badge } from "@/shared/ui/badge";
import { Button } from "@/shared/ui/button";
import { EmptyState } from "@/shared/ui/empty-state";
import { ErrorState } from "@/shared/ui/error-state";
import { LoadingState } from "@/shared/ui/loading-state";
import { useContact, useContacts, getContactTimeline, listContactFields } from "@/features/contacts/api";
import { contactName } from "@/features/contacts/contactForm";
import { ContactSheet } from "@/features/contacts/ContactSheet";
import { useConversation } from "@/features/inbox/queries";
import { useState } from "react";
import { initials } from "@/shared/lib/format";

export function CustomerPanel({ conversationId }: { conversationId: string }) {
  const { id: workspaceId } = useWorkspace();
  const path = useAccountPath();
  const conversation = useConversation(conversationId);
  const contactId = conversation.data?.contact?.id ?? "";
  const contact = useContact(contactId);
  const contacts = useContacts("");
  const fields = useQuery({ queryKey: ["contact-fields", workspaceId], queryFn: () => listContactFields(workspaceId), enabled: Boolean(contactId) });
  const timeline = useInfiniteQuery({ queryKey: ["contacts", workspaceId, "timeline", contactId], initialPageParam: "", enabled: Boolean(contactId), queryFn: ({ pageParam }) => getContactTimeline(workspaceId, contactId, pageParam), getNextPageParam: (page) => page.next_cursor || undefined });
  const [mergeOpen, setMergeOpen] = useState(false);
  if (conversation.isPending || (contactId && contact.isPending)) return <div className="p-4"><LoadingState label="Loading customer context" rows={3} /></div>;
  if (conversation.isError) return <div className="p-4"><ErrorState title="Customer context unavailable" error={conversation.error} onRetry={() => { void conversation.refetch(); }} /></div>;
  if (!contactId || !contact.data) return <div className="p-4"><EmptyState title="No customer profile" description="This conversation is not linked to a CRM contact." /></div>;
  const data = contact.data;
  const events = timeline.data?.pages.flatMap((page) => page.items) ?? [];

  return <div className="grid">
    <header className="border-b border-border px-4 pb-3 pt-4"><p className="text-xs font-medium uppercase tracking-[0.12em] text-muted-foreground">Customer</p><div className="mt-3 flex items-center gap-3"><span className="grid size-11 shrink-0 place-items-center rounded-full bg-secondary text-sm font-semibold text-secondary-foreground" aria-hidden="true">{initials(contactName(data))}</span><div className="min-w-0"><h2 className="truncate font-semibold">{contactName(data)}</h2>{data.company && <p className="truncate text-xs text-muted-foreground">{data.company}</p>}</div></div><p className="mt-2 break-words text-xs text-muted-foreground">{data.identities.map((identity) => identity.value).join(" · ") || "No contact methods"}</p><Link className="mt-2 inline-block text-xs font-medium text-primary underline-offset-4 hover:underline" to={path("people", data.id)}>Open people profile</Link></header>
    <div className="grid gap-0 px-4">
    <section className="grid gap-2 border-b border-border py-4"><h3 className="text-sm font-semibold">Lifecycle</h3><Badge variant="secondary" className="w-fit rounded-full px-2.5">{data.lifecycle_stage || "Unspecified"}</Badge></section>
    <section className="grid gap-2 border-b border-border py-4"><h3 className="text-sm font-semibold">Tags</h3>{data.tags.length ? <div className="flex flex-wrap gap-1.5">{data.tags.map((tag) => <Badge key={tag} variant="outline" className="rounded-full">{tag}</Badge>)}</div> : <p className="text-sm text-muted-foreground">No tags</p>}</section>
    <section className="grid gap-2 border-b border-border py-4"><h3 className="text-sm font-semibold">Custom fields</h3>{fields.isError ? <ErrorState title="Field definitions unavailable" onRetry={() => { void fields.refetch(); }} /> : Object.keys(data.custom_fields).length ? <dl className="grid gap-3">{Object.entries(data.custom_fields).map(([name, value]) => <div key={name} className="grid gap-0.5 text-sm"><dt className="text-xs text-muted-foreground">{name}</dt><dd className="break-words">{typeof value === "string" ? value : JSON.stringify(value)}</dd></div>)}</dl> : <p className="text-sm text-muted-foreground">No custom fields saved.</p>}</section>
    <section className="grid gap-2 border-b border-border py-4"><h3 className="text-sm font-semibold">Conversation history</h3>{data.conversations.length ? <ul className="grid gap-2">{data.conversations.map((item) => <li key={item.id}><Link className="block rounded-lg border border-border p-2.5 text-sm hover:bg-accent focus-visible:outline-none focus-visible:ring-[3px] focus-visible:ring-ring" to={path("inbox", item.id)}><span className="block line-clamp-2 font-medium">{item.subject || item.preview || "Conversation"}</span><span className="mt-1 block text-xs capitalize text-muted-foreground">{item.status.replaceAll("_", " ")} · {item.channel}</span></Link></li>)}</ul> : <p className="text-sm text-muted-foreground">No linked conversations.</p>}</section>
    <section className="grid gap-2 py-4"><h3 className="text-sm font-semibold">Customer timeline</h3>{timeline.isError ? <ErrorState title="Timeline unavailable" onRetry={() => { void timeline.refetch(); }} /> : events.length ? <><ol className="grid gap-3 border-l border-border pl-3">{events.map((event) => <li key={event.id}><p className="text-sm font-medium">{event.title}</p><p className="text-xs text-muted-foreground">{new Date(event.at).toLocaleString()} · {event.kind}</p>{event.body && <p className="text-sm text-muted-foreground">{event.body}</p>}</li>)}</ol>{timeline.hasNextPage && <Button variant="outline" size="sm" disabled={timeline.isFetchingNextPage} onClick={() => { void timeline.fetchNextPage(); }}>Load older activity</Button>}</> : timeline.isPending ? <p role="status" className="text-sm text-muted-foreground">Loading timeline…</p> : <p className="text-sm text-muted-foreground">No customer activity yet.</p>}</section>
    {data.can_manage && <Button variant="outline" onClick={() => { setMergeOpen(true); }}>Merge contact</Button>}
    {mergeOpen && <ContactSheet contactId={data.id} contacts={contacts.data?.items ?? []} onClose={() => { setMergeOpen(false); }} />}
    </div>
  </div>;
}
