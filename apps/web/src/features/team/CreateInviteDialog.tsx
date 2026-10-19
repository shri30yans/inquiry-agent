import { useState } from "react";
import type { SyntheticEvent } from "react";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "zod";
import { Check, Copy } from "lucide-react";
import { Button } from "@/shared/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/shared/ui/dialog";
import { Form, FormControl, FormDescription, FormField, FormItem, FormLabel, FormMessage } from "@/shared/ui/form";
import { Input } from "@/shared/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/shared/ui/select";
import { errorMessage } from "./errorMessage";
import { dateTime } from "@/shared/lib/format";
import { roleDescriptions, roleLabels, useTeamMutations, type CreatedInviteLink } from "./api";

const NOTE_LIMIT = 200;
const inviteSchema = z.object({ role: z.enum(["agent", "admin", "owner"]), note: z.string().max(NOTE_LIMIT) });
type InviteFields = z.infer<typeof inviteSchema>;

interface CreateInviteDialogProps {
  open: boolean;
  workspaceName: string;
  onClose: () => void;
}

/** Creates an invite link and shows it once, with what it grants and until when. */
export function CreateInviteDialog({ open, workspaceName, onClose }: CreateInviteDialogProps) {
  const { createLink } = useTeamMutations();
  const [created, setCreated] = useState<CreatedInviteLink | null>(null);
  const form = useForm<InviteFields>({ resolver: zodResolver(inviteSchema), defaultValues: { role: "agent", note: "" } });

  function close() {
    setCreated(null);
    form.reset({ role: "agent", note: "" });
    createLink.reset();
    onClose();
  }

  function submit(event: SyntheticEvent<HTMLFormElement>) {
    void form.handleSubmit(({ role, note }) => {
      createLink.mutate({ role, note: note.trim() }, { onSuccess: (invite) => { setCreated(invite); } });
    })(event);
  }

  if (created) {
    return (
      <Dialog open={open} onOpenChange={(next) => { if (!next) close(); }}>
        <DialogContent>
          <DialogHeader><DialogTitle>Share this invite link</DialogTitle></DialogHeader>
          <p className="text-sm text-muted-foreground">Anyone with this link can join <strong>{workspaceName}</strong> as {roleLabels[created.role].toLowerCase()} until {dateTime(created.expires_at)}. It works once. Send it privately; it won&apos;t be shown again.</p>
          <CopyableLink url={created.url} />
          <DialogFooter><Button onClick={close}>Done</Button></DialogFooter>
        </DialogContent>
      </Dialog>
    );
  }

  return (
    <Dialog open={open} onOpenChange={(next) => { if (!next) close(); }}>
      <DialogContent>
        <DialogHeader><DialogTitle>Invite a teammate</DialogTitle><DialogDescription>Create a one-time link to share with them. Inquiry doesn&apos;t send invitation emails.</DialogDescription></DialogHeader>
        <Form {...form}>
          <form id="create-invite" className="grid gap-4" onSubmit={submit}>
            <FormField control={form.control} name="role" render={({ field }) => <FormItem><FormLabel>Role</FormLabel><Select value={field.value} onValueChange={field.onChange}><FormControl><SelectTrigger><SelectValue /></SelectTrigger></FormControl><SelectContent><SelectItem value="agent">{roleLabels.agent}</SelectItem><SelectItem value="admin">{roleLabels.admin}</SelectItem><SelectItem value="owner">{roleLabels.owner}</SelectItem></SelectContent></Select><FormDescription>{roleDescriptions[field.value]}</FormDescription><FormMessage /></FormItem>} />
            <FormField control={form.control} name="note" render={({ field }) => <FormItem><FormLabel>Who is it for? (optional)</FormLabel><FormControl><Input {...field} maxLength={NOTE_LIMIT} placeholder="Front desk, Rahul" /></FormControl><FormDescription>Only you and other owners see this.</FormDescription><FormMessage /></FormItem>} />
            {createLink.isError ? <p className="text-sm font-medium text-destructive" role="alert">{errorMessage(createLink.error)}</p> : null}
          </form>
        </Form>
        <DialogFooter><Button variant="outline" onClick={close}>Cancel</Button><Button type="submit" form="create-invite" disabled={createLink.isPending} aria-busy={createLink.isPending}>Create link</Button></DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

function CopyableLink({ url }: { url: string }) {
  const [copied, setCopied] = useState(false);
  return (
    <div className="flex min-w-0 gap-2 max-sm:flex-col">
      <input className="h-9 min-w-0 flex-1 rounded-md border border-input bg-muted px-3 text-sm focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring" readOnly value={url} aria-label="Invite link" onFocus={(event) => { event.currentTarget.select(); }} />
      <Button onClick={() => {
          void navigator.clipboard.writeText(url).then(() => { setCopied(true); });
        }}
      >
        {copied ? <Check size={16} aria-hidden /> : <Copy size={16} aria-hidden />}
        {copied ? "Copied" : "Copy"}
      </Button>
    </div>
  );
}
