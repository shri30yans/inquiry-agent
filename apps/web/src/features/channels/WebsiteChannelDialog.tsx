import { useId, useState, type SyntheticEvent } from "react";
import { Link } from "react-router";
import { useAccountPath } from "@/features/session/workspace";
import { Badge } from "@/shared/ui/badge";
import { Button } from "@/shared/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/shared/ui/dialog";
import { Input } from "@/shared/ui/input";
import { Label } from "@/shared/ui/label";
import { Textarea } from "@/shared/ui/textarea";
import { errorMessage } from "./errorMessage";
import { toast } from "sonner";
import type { Channel } from "@/shared/api/channelTypes";
import { useSaveWebsiteChannel } from "./api";
import { accountStatusLabel, channelTitle } from "./status";
import { toWebsiteInput, validateWebsiteDraft, websiteDraftFrom, type WebsiteFieldErrors } from "./websiteForm";

interface WebsiteChannelDialogProps {
  channel: Channel | undefined;
  onClose: () => void;
  onSaved: (id: string) => void;
}

export function WebsiteChannelDialog({ channel, onClose, onSaved }: WebsiteChannelDialogProps) {
  const formId = useId();
  const path = useAccountPath();
  const save = useSaveWebsiteChannel((id) => {
    onSaved(id);
    toast.success(channel ? "Website API settings saved" : "Website API created");
  });
  const [draft, setDraft] = useState(() => websiteDraftFrom(channel));
  const [errors, setErrors] = useState<WebsiteFieldErrors>({});
  const [failure, setFailure] = useState<string>();
  const update = (values: Partial<typeof draft>) => {
    setDraft((current) => ({ ...current, ...values }));
  };

  function submit(event: SyntheticEvent) {
    event.preventDefault();
    const nextErrors = validateWebsiteDraft(draft);
    setErrors(nextErrors);
    if (Object.keys(nextErrors).length) return;
    setFailure(undefined);
    save.mutate({ accountId: channel?.id, input: toWebsiteInput(draft) }, {
      onError: (error) => { setFailure(errorMessage(error)); },
    });
  }

  const status = channel ? accountStatusLabel(channel.status) : undefined;
  return (
    <Dialog open onOpenChange={(open) => { if (!open) onClose(); }}><DialogContent>
      <DialogHeader><DialogTitle>{channel ? `Website API: ${channelTitle(channel)}` : "Add website API"}</DialogTitle><DialogDescription>Connect a website to the Inquiry inbox, then install the hosted chat or build your own interface.</DialogDescription></DialogHeader>
      {status ? <p>Status: <Badge variant={status.tone}>{channel?.status === "active" ? "Available" : status.label}</Badge></p> : null}
      <form id={formId} className="grid grid-cols-1 gap-4" onSubmit={submit} noValidate>
        <div className="grid gap-1.5"><Label htmlFor={`${formId}-name`}>Display name</Label><Input id={`${formId}-name`} value={draft.name} onChange={(event) => { update({ name: event.target.value }); }} aria-invalid={Boolean(errors.name)} maxLength={140} required />{errors.name ? <p className="text-xs text-destructive" role="alert">{errors.name}</p> : <p className="text-xs text-muted-foreground">A label for your team, for example Customer support.</p>}</div>
        <div className="grid gap-1.5"><Label htmlFor={`${formId}-origins`}>Allowed website origins</Label><Textarea id={`${formId}-origins`} value={draft.allowedOrigins} onChange={(event) => { update({ allowedOrigins: event.target.value }); }} aria-invalid={Boolean(errors.allowedOrigins)} placeholder="https://www.example.com" rows={4} required />{errors.allowedOrigins ? <p className="text-xs text-destructive" role="alert">{errors.allowedOrigins}</p> : <p className="text-xs text-muted-foreground">One exact HTTPS origin per line. HTTP is allowed for localhost during development. No paths or wildcards.</p>}</div>
      </form>
      {failure ? <p role="alert" className="text-sm text-destructive">{failure}</p> : null}

      <div className="grid gap-2 rounded-md bg-muted p-3 text-sm text-secondary-foreground">
        {channel ? <Button asChild variant="secondary"><Link to={path("channels",channel.id,"install")}>Install website chat →</Link></Button> : <p>After creating this channel, open Install to copy the embed snippet or custom API examples.</p>}
        <p>Only the origins listed above can use browser requests to this channel.</p>
      </div>
      <DialogFooter><Button variant="outline" onClick={onClose}>Close</Button><Button type="submit" form={formId} disabled={save.isPending} aria-busy={save.isPending}>{channel ? "Save channel settings" : "Create website channel"}</Button></DialogFooter>
    </DialogContent></Dialog>
  );
}
