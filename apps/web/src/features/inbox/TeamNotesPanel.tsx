import { useRef, useState, type SyntheticEvent } from "react";
import { zodResolver } from "@hookform/resolvers/zod";
import { useForm } from "react-hook-form";
import { z } from "zod";
import { useMembers, memberName } from "@/features/members/api";
import { Button } from "@/shared/ui/button";
import { ErrorState } from "@/shared/ui/error-state";
import { Form, FormControl, FormField, FormItem, FormLabel, FormMessage } from "@/shared/ui/form";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/shared/ui/select";
import { Textarea } from "@/shared/ui/textarea";
import { useAddTeamNote, useTeamNotes } from "./notes/api";

const schema = z.object({ body: z.string().trim().min(1, "Write a note first.").max(5000) });
type Values = z.infer<typeof schema>;

export function TeamNotesPanel({ conversationId, active }: { conversationId: string; active: boolean }) {
  const notes = useTeamNotes(conversationId, active);
  const add = useAddTeamNote(conversationId);
  const members = useMembers();
  const [mentioned, setMentioned] = useState<string[]>([]);
  const attempt = useRef<{ fingerprint: string; id: string } | null>(null);
  const form = useForm<Values>({ resolver: zodResolver(schema), defaultValues: { body: "" } });
  const items = notes.data?.pages.flatMap((page) => page.items) ?? [];
  const unique = items.filter((note, index) => items.findIndex((item) => item.id === note.id) === index);

  async function submit({ body }: Values) {
    const fingerprint = JSON.stringify([body.trim(), mentioned]);
    if (attempt.current?.fingerprint !== fingerprint) attempt.current = { fingerprint, id: crypto.randomUUID() };
    try {
      await add.mutateAsync({ client_request_id: attempt.current.id, body: body.trim(), mentioned_user_ids: mentioned });
      form.reset({ body: "" }); setMentioned([]); attempt.current = null;
    } catch (error) {
      form.setError("root", { message: error instanceof Error ? error.message : "The note could not be saved. Retry to confirm." });
    }
  }

  function handleSubmit(event: SyntheticEvent<HTMLFormElement>) {
    event.preventDefault();
    void form.handleSubmit(submit)(event);
  }

  return <div className="flex min-h-0 flex-1 flex-col overflow-y-auto">
    <div className="flex-1 space-y-3 p-4"><p className="text-xs text-muted-foreground">Only your team can see these notes.</p>
      {notes.isPending && <p role="status" className="text-sm text-muted-foreground">Loading team notes…</p>}
      {notes.isError && !notes.data && <ErrorState title="Team notes could not be loaded" error={notes.error} onRetry={() => { void notes.refetch(); }} />}
      {notes.data && unique.length === 0 && <p className="text-sm text-muted-foreground">No team notes yet.</p>}
      <ol className="grid gap-3" aria-label="Team notes, newest first">{unique.map((note) => <li key={note.id} className="rounded-lg border border-border bg-card p-3"><div className="flex justify-between gap-3 text-xs"><strong>{note.author_name}</strong><time dateTime={note.created_at}>{new Date(note.created_at).toLocaleString()}</time></div><p className="mt-2 whitespace-pre-wrap text-sm">{note.body}</p>{note.mentioned_user_ids.length > 0 && <p className="mt-2 text-xs text-muted-foreground">Teammates mentioned: {note.mentioned_user_ids.map((id) => memberName(members.data?.find((member) => member.id === id) ?? { display_name: "Teammate", email: "" })).join(", ")}</p>}</li>)}</ol>
      {notes.hasNextPage && <Button variant="outline" size="sm" disabled={notes.isFetchingNextPage} onClick={() => { void notes.fetchNextPage(); }}>Load older notes</Button>}
    </div>
    <Form {...form}><form className="grid gap-3 border-t border-border p-4" onSubmit={handleSubmit}>
      {members.isError ? <p className="text-xs text-muted-foreground">Teammate mentions are unavailable.</p> : <Select value="none" disabled={members.isPending || add.isPending} onValueChange={(id) => { const member = members.data?.find((item) => item.id === id); if (!member || mentioned.includes(id)) return; setMentioned((old) => [...old, id]); form.setValue("body", `${form.getValues("body")}${form.getValues("body").endsWith(" ") || !form.getValues("body") ? "" : " "}@${memberName(member)} `, { shouldDirty: true }); }}><SelectTrigger aria-label="Mention a teammate"><SelectValue placeholder="Mention a teammate" /></SelectTrigger><SelectContent><SelectItem value="none">Mention teammate…</SelectItem>{members.data?.map((member) => <SelectItem key={member.id} value={member.id}>{memberName(member)}</SelectItem>)}</SelectContent></Select>}
      {mentioned.length > 0 && <p className="text-xs text-muted-foreground">Mentioned: {mentioned.map((id) => memberName(members.data?.find((member) => member.id === id) ?? { display_name: "Teammate", email: "" })).join(", ")}</p>}
      <FormField control={form.control} name="body" render={({ field }) => <FormItem><FormLabel>Private team note</FormLabel><FormControl><Textarea {...field} rows={3} maxLength={5000} placeholder="Share context or a handoff note…" /></FormControl><FormMessage /></FormItem>} />
      {form.formState.errors.root && <p role="alert" className="text-sm text-destructive">{form.formState.errors.root.message}</p>}
      <div className="flex justify-end"><Button type="submit" disabled={add.isPending}>{add.isPending ? "Saving…" : "Add note"}</Button></div>
    </form></Form>
  </div>;
}
