import { useRef, useState } from "react";
import { useNavigate, useParams } from "react-router";
import { Download, Search, Upload, Users } from "lucide-react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Button } from "@/shared/ui/button";
import { EmptyState } from "@/shared/ui/empty-state";
import { ErrorState } from "@/shared/ui/error-state";
import { Input } from "@/shared/ui/input";
import { LoadingState } from "@/shared/ui/loading-state";
import { PageHeader } from "@/shared/ui/page-header";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/shared/ui/table";
import { useWorkspace } from "@/features/session/workspace";
import { useAccountPath } from "@/features/session/workspace";
import { contactKeys, exportContacts, importContacts, useContacts, type ContactListItem } from "./api";
import { ContactSheet } from "./ContactSheet";
import { contactName } from "./contactForm";

export function ContactsPage() {
  const { contactId } = useParams();
  const navigate = useNavigate();
  const path = useAccountPath();
  const [search, setSearch] = useState("");
  const [message, setMessage] = useState("");
  const [importAttempt, setImportAttempt] = useState<{ file: File; importId: string } | null>(null);
  const fileRef = useRef<HTMLInputElement>(null);
  const { id: workspaceId } = useWorkspace();
  const client = useQueryClient();
  const contacts = useContacts(search);
  const importing = useMutation({
    mutationFn: async (attempt: { file: File; importId: string }) => importContacts(workspaceId, await attempt.file.text(), attempt.importId),
    onSuccess: (result) => {
      setMessage(`Imported ${result.created} contacts${result.errors.length ? `; ${result.errors.length} rows need attention` : ""}.`);
      setImportAttempt(null);
      void client.invalidateQueries({ queryKey: contactKeys.all(workspaceId) });
    },
  });
  const exporting = useMutation({
    mutationFn: () => exportContacts(workspaceId),
    onSuccess: (blob) => {
      const href = URL.createObjectURL(blob);
      const anchor = document.createElement("a");
      anchor.href = href;
      anchor.download = "contacts.csv";
      anchor.click();
      URL.revokeObjectURL(href);
    },
  });
  const items = contacts.data?.items ?? [];

  return <main className="mx-auto flex min-h-0 w-full max-w-[1480px] flex-1 flex-col gap-6 overflow-auto px-4 py-6 sm:px-8 lg:px-12">
    <PageHeader title="People" description="One customer profile across channels, with tags and conversation history." actions={<>
      <Button variant="outline" disabled={exporting.isPending} onClick={() => { exporting.mutate(); }}><Download />Export CSV</Button>
      <Button disabled={importing.isPending} onClick={() => fileRef.current?.click()}><Upload />Import CSV</Button>
      <input ref={fileRef} className="sr-only" type="file" accept=".csv,text/csv" aria-label="Choose a contacts CSV file" onChange={(event) => { const file = event.target.files?.[0]; if (file) { const attempt = { file, importId: crypto.randomUUID() }; setImportAttempt(attempt); importing.mutate(attempt); } event.currentTarget.value = ""; }} />
    </>} />
    <div className="flex min-h-0 flex-col gap-4">
      <label className="relative block w-full max-w-md"><span className="sr-only">Search contacts</span><Search className="pointer-events-none absolute left-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" aria-hidden /><Input className="pl-9" type="search" value={search} maxLength={160} placeholder="Name, company, email or tag" onChange={(event) => { setSearch(event.target.value); }} /></label>
      {message && <p role="status" className="text-sm text-muted-foreground">{message}</p>}
      {importing.isError && <div className="flex flex-wrap items-center gap-2" role="alert"><p className="text-sm text-destructive">{importing.error.message}</p>{importAttempt && <Button variant="outline" size="sm" disabled={importing.isPending} onClick={() => { importing.mutate(importAttempt); }}>Retry the same import</Button>}</div>}
      {exporting.isError && <ErrorState title="Export failed" description="Contacts could not be exported." onRetry={() => { exporting.mutate(); }} />}
      {contacts.isPending ? <LoadingState label="Loading people" /> : contacts.isError ? <ErrorState title="People could not be loaded" error={contacts.error} onRetry={() => { void contacts.refetch(); }} /> : items.length === 0 ? <EmptyState icon={<Users />} title={search ? "No matching people" : "No people yet"} description={search ? "Try a different search." : "Import a CSV to add existing customers."} action={!search ? <Button onClick={() => fileRef.current?.click()}>Import CSV</Button> : undefined} /> : <div className="min-h-0 overflow-auto rounded-lg border border-border bg-card">
        <Table><TableHeader><TableRow><TableHead>Name</TableHead><TableHead>Company</TableHead><TableHead>Tags</TableHead><TableHead>Conversations</TableHead><TableHead>Last active</TableHead></TableRow></TableHeader><TableBody>{items.map((contact) => <ContactRow key={contact.id} contact={contact} onOpen={() => { void navigate(path("people", contact.id)); }} />)}</TableBody></Table>
        {contacts.hasNextPage && <div className="flex justify-center border-t border-border p-3"><Button variant="outline" disabled={contacts.isFetchingNextPage} onClick={() => { void contacts.fetchNextPage(); }}>{contacts.isFetchingNextPage ? "Loading…" : "Load more contacts"}</Button></div>}
      </div>}
    </div>
    {contactId && <ContactSheet contactId={contactId} contacts={items} onClose={() => { void navigate(path("people")); }} />}
  </main>;
}

function ContactRow({ contact, onOpen }: { contact: ContactListItem; onOpen: () => void }) {
  return <TableRow><TableCell><Button variant="link" className="h-auto p-0" onClick={onOpen}>{contactName(contact)}</Button><p className="text-xs text-muted-foreground">{contact.lifecycle_stage || "No lifecycle stage"}</p></TableCell><TableCell>{contact.company || "—"}</TableCell><TableCell><div className="flex flex-wrap gap-1">{contact.tags.map((tag) => <span key={tag} className="rounded-full bg-secondary px-2 py-0.5 text-xs">{tag}</span>)}</div></TableCell><TableCell>{contact.conversation_count}</TableCell><TableCell>{contact.last_active_at ? new Date(contact.last_active_at).toLocaleDateString() : "—"}</TableCell></TableRow>;
}
