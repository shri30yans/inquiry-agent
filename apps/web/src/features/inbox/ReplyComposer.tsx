import { useRef, useState, type SyntheticEvent } from "react";
import { zodResolver } from "@hookform/resolvers/zod";
import { useForm } from "react-hook-form";
import { z } from "zod";
import { useQuery } from "@tanstack/react-query";
import { useWorkspace } from "@/features/session/workspace";
import { Button } from "@/shared/ui/button";
import { Form, FormControl, FormField, FormItem, FormLabel, FormMessage } from "@/shared/ui/form";
import { Input } from "@/shared/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/shared/ui/select";
import { Textarea } from "@/shared/ui/textarea";
import { listEmailReplyTemplates, type ConversationDetail } from "./api";
import { useSendReply } from "./queries";
import { attemptFor, type ReplyAttempt } from "./composer/replyAttempt";

const schema = z.object({ subject: z.string().max(998), body: z.string().trim().min(1, "Write a reply before sending.").max(10000) });
type Values = z.infer<typeof schema>;

export function ReplyComposer({ conversation, initialDraft }: { conversation: ConversationDetail; initialDraft?: { id: string; body: string } }) {
  const { id: workspaceId } = useWorkspace();
  const send = useSendReply(conversation.id);
  const templates = useQuery({ queryKey: ["email-reply-templates", workspaceId], queryFn: () => listEmailReplyTemplates(workspaceId), enabled: conversation.channel === "email" });
  const [draftId, setDraftId] = useState("");
  const attempt = useRef<ReplyAttempt | null>(null);
  const form = useForm<Values>({ resolver: zodResolver(schema), defaultValues: { subject: "", body: "" } });

  function applyDraft(draft: { id: string; body: string }) {
    setDraftId(draft.id);
    form.setValue("body", draft.body, { shouldValidate: true, shouldDirty: true });
  }

  async function submit(values: Values) {
    const content = { body: values.body.trim(), ...(conversation.channel === "email" && values.subject.trim() ? { subject: values.subject.trim() } : {}), ...(draftId ? { draft_id: draftId } : {}) };
    const selectedAttempt = attemptFor(attempt.current, conversation.id, content, () => crypto.randomUUID());
    attempt.current = selectedAttempt;
    try {
      await send.mutateAsync({ ...content, client_request_id: selectedAttempt.requestId });
      form.reset({ subject: "", body: "" });
      setDraftId("");
      attempt.current = null;
    } catch (error) {
      form.setError("root", { message: error instanceof Error ? error.message : "The reply could not be sent. Retry to confirm its delivery." });
    }
  }

  function handleSubmit(event: SyntheticEvent<HTMLFormElement>) {
    event.preventDefault();
    void form.handleSubmit(submit)(event);
  }

  return <Form {...form}><form className="grid gap-2.5 border-t border-border bg-card px-4 pb-4 pt-3" onSubmit={handleSubmit}>
    {conversation.channel === "email" && <div className="flex flex-wrap items-end gap-2"><FormField control={form.control} name="subject" render={({ field }) => <FormItem className="min-w-0 flex-1"><FormLabel>Subject</FormLabel><FormControl><Input {...field} placeholder="Reply subject" /></FormControl><FormMessage /></FormItem>} />{templates.isPending ? <span className="text-xs text-muted-foreground">Loading saved replies…</span> : templates.isError ? <span role="alert" className="text-xs text-destructive">Saved replies unavailable</span> : templates.data.length > 0 && <Select onValueChange={(id) => { const template = templates.data.find((item) => item.id === id); if (template) { form.setValue("subject", template.subject); form.setValue("body", template.body_text, { shouldValidate: true }); setDraftId(""); } }}><SelectTrigger className="w-48" aria-label="Insert saved reply"><SelectValue placeholder="Saved replies" /></SelectTrigger><SelectContent>{templates.data.map((template) => <SelectItem key={template.id} value={template.id}>{template.label}</SelectItem>)}</SelectContent></Select>}</div>}
    <FormField control={form.control} name="body" render={({ field }) => <FormItem><FormLabel className="text-xs font-medium text-muted-foreground">Reply to customer</FormLabel><FormControl><Textarea {...field} data-reply-composer rows={3} maxLength={10000} placeholder="Write a reply…" className="min-h-24 resize-y rounded-xl border-border bg-background px-3.5 py-3 text-sm leading-6 focus-visible:ring-primary" /></FormControl><FormMessage /></FormItem>} />
    {initialDraft && <Button type="button" variant="outline" size="sm" className="w-fit" onClick={() => { applyDraft(initialDraft); }}>Use suggested draft</Button>}
    {form.formState.errors.root && <p role="alert" className="text-sm text-destructive">{form.formState.errors.root.message}</p>}
    {send.isError && !form.formState.errors.root && <p role="alert" className="text-sm text-destructive">Reply failed. Check the conversation and retry.</p>}
    {conversation.channel === "whatsapp" && !conversation.whatsapp_service_window_open && <p className="text-sm text-muted-foreground">The WhatsApp service window is closed. An approved WhatsApp template is required to reply.</p>}
    <div className="flex items-center justify-between gap-3"><span role="status" className="text-xs text-muted-foreground">{send.isSuccess ? "Reply sent" : "Only your team can see internal notes."}</span><Button type="submit" className="rounded-lg px-5" disabled={send.isPending || (conversation.channel === "whatsapp" && !conversation.whatsapp_service_window_open)}>{send.isPending ? "Sending…" : "Send reply"}</Button></div>
  </form></Form>;
}
