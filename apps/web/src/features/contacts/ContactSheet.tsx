import { useState } from "react";
import { Link } from "react-router";
import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useWorkspace, useAccountPath } from "@/features/session/workspace";
import { AlertDialog, AlertDialogAction, AlertDialogCancel, AlertDialogContent, AlertDialogDescription, AlertDialogFooter, AlertDialogHeader, AlertDialogTitle } from "@/shared/ui/alert-dialog";
import { Button } from "@/shared/ui/button";
import { ErrorState } from "@/shared/ui/error-state";
import { Input } from "@/shared/ui/input";
import { LoadingState } from "@/shared/ui/loading-state";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/shared/ui/select";
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from "@/shared/ui/sheet";
import { contactKeys, getContactTimeline, listContactFields, mergeContact, setContactLifecycle, useContact, type ContactFieldDefinition, type ContactListItem, type JsonValue } from "./api";
import { contactName } from "./contactForm";

const lifecycleStages = ["lead", "qualified", "customer", "churned"] as const;

export function ContactSheet({ contactId, contacts, onClose }: { contactId: string; contacts: ContactListItem[]; onClose: () => void }) {
  const { id: workspaceId } = useWorkspace();
  const path = useAccountPath();
  const client = useQueryClient();
  const profile = useContact(contactId);
  const fields = useQuery({ queryKey: ["contact-fields", workspaceId], queryFn: () => listContactFields(workspaceId) });
  const timeline = useInfiniteQuery({
    queryKey: ["contacts", workspaceId, "timeline", contactId], initialPageParam: "",
    queryFn: ({ pageParam }) => getContactTimeline(workspaceId, contactId, pageParam),
    getNextPageParam: (page) => page.next_cursor || undefined,
  });
  const [targetId, setTargetId] = useState("");
  const [reason, setReason] = useState("");
  const [confirmMerge, setConfirmMerge] = useState(false);
  const updateStage = useMutation({ mutationFn: (stage: string) => setContactLifecycle(workspaceId, contactId, stage), onSuccess: async () => { await Promise.all([client.invalidateQueries({ queryKey: contactKeys.all(workspaceId) }), profile.refetch(), timeline.refetch()]); } });
  const merge = useMutation({ mutationFn: () => mergeContact(workspaceId, contactId, targetId, reason), onSuccess: async () => { await client.invalidateQueries({ queryKey: contactKeys.all(workspaceId) }); onClose(); } });
  const contact = profile.data;
  const fieldTypes = new Map((fields.data?.items ?? []).map((field) => [field.name, field]));

  return <Sheet open onOpenChange={(open) => { if (!open) onClose(); }}>
    <SheetContent className="flex w-[min(100vw,34rem)] max-w-none flex-col overflow-y-auto p-0 sm:max-w-none">
      <SheetHeader className="border-b border-border p-5 pr-14 text-left">
        <SheetTitle>{contact ? contactName(contact) : "Contact details"}</SheetTitle>
        <SheetDescription>Customer profile and CRM history</SheetDescription>
      </SheetHeader>
      {profile.isPending ? <div className="p-5"><LoadingState label="Loading contact" /></div> : profile.isError ? <div className="p-5"><ErrorState title="Contact could not be loaded" error={profile.error} onRetry={() => { void profile.refetch(); }} /></div> : contact ? <div className="space-y-6 p-5">
        <section className="space-y-2"><h3 className="text-sm font-semibold">Lifecycle stage</h3><Select value={contact.lifecycle_stage} disabled={!contact.can_manage || updateStage.isPending} onValueChange={(value) => { updateStage.mutate(value); }}><SelectTrigger aria-label="Lifecycle stage"><SelectValue /></SelectTrigger><SelectContent>{lifecycleStages.map((stage) => <SelectItem key={stage} value={stage}>{stage}</SelectItem>)}</SelectContent></Select>{updateStage.isError && <p role="alert" className="text-sm text-destructive">{updateStage.error.message}</p>}</section>
        <Section title="Tags">{contact.tags.length ? <div className="flex flex-wrap gap-2">{contact.tags.map((tag) => <span key={tag} className="rounded-full bg-secondary px-2.5 py-1 text-xs">{tag}</span>)}</div> : <p className="text-sm text-muted-foreground">No tags on this contact.</p>}</Section>
        <Section title="Contact methods">{contact.identities.length ? <dl className="grid gap-2">{contact.identities.map((identity) => <div key={`${identity.kind}-${identity.value}`} className="grid grid-cols-[8rem_1fr] gap-3 text-sm"><dt className="text-muted-foreground">{identity.kind}</dt><dd className="break-all">{identity.value}<span className="ml-2 text-xs text-muted-foreground">{identity.verified_by}</span></dd></div>)}</dl> : <p className="text-sm text-muted-foreground">No contact methods.</p>}</Section>
        <Section title="Custom fields">{fields.isPending ? <p className="text-sm text-muted-foreground">Loading field definitions…</p> : fields.isError ? <ErrorState title="Custom field types unavailable" onRetry={() => { void fields.refetch(); }} /> : <CustomFieldValues values={contact.custom_fields} definitions={fieldTypes} />}</Section>
        <Section title="Conversation history">{contact.conversations.length ? <ul className="divide-y divide-border rounded-md border border-border">{contact.conversations.map((conversation) => <li key={conversation.id}><Link onClick={onClose} className="block p-3 hover:bg-accent focus-visible:outline-none focus-visible:ring-[3px] focus-visible:ring-ring" to={path("inbox", conversation.id)}><span className="block font-medium">{conversation.subject || conversation.preview || "Conversation"}</span><span className="mt-1 block text-xs text-muted-foreground">{conversation.status} · {conversation.channel}{conversation.last_message_at ? ` · ${new Date(conversation.last_message_at).toLocaleString()}` : ""}</span></Link></li>)}</ul> : <p className="text-sm text-muted-foreground">No conversations linked to this contact.</p>}</Section>
        <Section title="Customer timeline">{timeline.isPending ? <LoadingState label="Loading customer timeline" rows={2} /> : timeline.isError ? <ErrorState title="Timeline could not be loaded" error={timeline.error} onRetry={() => { void timeline.refetch(); }} /> : <><ol className="space-y-4 border-l border-border pl-4">{timeline.data.pages.flatMap((page) => page.items).map((item) => <li key={item.id}><p className="text-sm font-medium">{item.title}</p><p className="text-xs text-muted-foreground">{new Date(item.at).toLocaleString()} · {item.kind}</p>{item.body && <p className="mt-1 text-sm text-muted-foreground">{item.body}</p>}</li>)}</ol>{timeline.data.pages.every((page) => page.items.length === 0) && <p className="text-sm text-muted-foreground">No activity recorded.</p>}{timeline.hasNextPage && <Button variant="outline" size="sm" disabled={timeline.isFetchingNextPage} onClick={() => { void timeline.fetchNextPage(); }}>Load older activity</Button>}</>}</Section>
        {contact.can_manage && <Section title="Merge contact"><p className="text-sm text-muted-foreground">Move this profile’s identities and history into another contact.</p><Select value={targetId} onValueChange={setTargetId}><SelectTrigger aria-label="Merge into contact"><SelectValue placeholder="Choose a contact" /></SelectTrigger><SelectContent>{contacts.filter((item) => item.id !== contactId).map((item) => <SelectItem key={item.id} value={item.id}>{contactName(item)}</SelectItem>)}</SelectContent></Select><label className="grid gap-1 text-sm">Reason<Input value={reason} maxLength={240} onChange={(event) => { setReason(event.target.value); }} /></label>{merge.isError && <p role="alert" className="text-sm text-destructive">{merge.error.message}</p>}<Button variant="destructive" disabled={!targetId || !reason.trim()} onClick={() => { setConfirmMerge(true); }}>Merge contact</Button><AlertDialog open={confirmMerge} onOpenChange={setConfirmMerge}><AlertDialogContent><AlertDialogHeader><AlertDialogTitle>Merge this contact?</AlertDialogTitle><AlertDialogDescription>This moves the source contact’s identities and history to the selected contact. This action cannot be undone.</AlertDialogDescription></AlertDialogHeader><AlertDialogFooter><AlertDialogCancel>Cancel</AlertDialogCancel><AlertDialogAction disabled={merge.isPending} onClick={() => { merge.mutate(); }}>{merge.isPending ? "Merging…" : "Confirm merge"}</AlertDialogAction></AlertDialogFooter></AlertDialogContent></AlertDialog></Section>}
      </div> : null}
    </SheetContent>
  </Sheet>;
}

function Section({ title, children }: { title: string; children: React.ReactNode }) {
  return <section className="grid gap-2"><h3 className="text-sm font-semibold">{title}</h3>{children}</section>;
}

function CustomFieldValues({ values, definitions }: { values: Record<string, JsonValue>; definitions: Map<string, ContactFieldDefinition> }) {
  const entries = Object.entries(values);
  if (!entries.length) return <p className="text-sm text-muted-foreground">No custom fields saved.</p>;
  return <dl className="divide-y divide-border rounded-md border border-border">{entries.map(([name, value]) => <div key={name} className="grid grid-cols-[1fr_1fr] gap-3 p-3 text-sm"><dt className="text-muted-foreground">{name}<span className="ml-1 text-xs">{definitions.get(name)?.type ?? "text"}</span></dt><dd className="break-words">{formatField(value, definitions.get(name))}</dd></div>)}</dl>;
}

function formatField(value: JsonValue, definition?: ContactFieldDefinition): string {
  if (definition?.type === "boolean") return value ? "Yes" : "No";
  if (definition?.type === "date" && typeof value === "string") return new Date(`${value}T00:00:00`).toLocaleDateString();
  return typeof value === "string" ? value : JSON.stringify(value);
}
