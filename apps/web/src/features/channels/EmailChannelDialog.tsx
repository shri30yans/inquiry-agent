import { useState } from "react";
import { Button } from "@/shared/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/shared/ui/dialog";
import { Input } from "@/shared/ui/input";
import { Label } from "@/shared/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/shared/ui/select";
import type { Channel } from "@/shared/api/channelTypes";
import type { EmailDirection } from "./api";
import { emailDraftFrom, type DirectionDraft, type EmailFieldErrors } from "./emailForm";
import { EMAIL_PROVIDER_PRESETS, getEmailProviderPreset, inferEmailProvider, type EmailProviderId } from "./emailProviderGuide";
import { EmailDirectionStep } from "./EmailDirectionStep";
import { channelTitle } from "./status";

interface EmailChannelDialogProps {
  /** The account being edited; undefined while connecting a new one. */
  channel: Channel | undefined;
  onClose: () => void;
  onSaved: (id: string) => void;
}

const noErrors: Record<EmailDirection, EmailFieldErrors> = { inbox: {}, outbox: {} };

export function EmailChannelDialog({ channel, onClose, onSaved }: EmailChannelDialogProps) {
  const [draft, setDraft] = useState(() => emailDraftFrom(channel));
  const [provider, setProvider] = useState<EmailProviderId>(() => {
    if (!channel) return "choose";
    const inferred = inferEmailProvider(channel.address, channel.email_setup?.inbox.server, channel.email_setup?.outbox.server);
    return inferred === "choose" ? "custom" : inferred;
  });
  const [errors, setErrors] = useState(noErrors);
  const addressError = errors.inbox.address ?? errors.outbox.address;

  const updateDirection = (direction: EmailDirection, values: Partial<DirectionDraft>) => {
    setDraft((current) => ({ ...current, [direction]: { ...current[direction], ...values } }));
  };

  const stepProps = (direction: EmailDirection) => ({
    direction,
    draft,
    channel,
    provider,
    errors: errors[direction],
    onChange: (values: Partial<DirectionDraft>) => { updateDirection(direction, values); },
    onErrors: (next: EmailFieldErrors) => { setErrors((current) => ({ ...current, [direction]: next })); },
    onSaved,
  });

  const chooseProvider = (id: EmailProviderId) => {
    setProvider(id);
    const preset = getEmailProviderPreset(id);
    if (!preset) return;
    setDraft((current) => ({
      ...current,
      inbox: { ...current.inbox, server: preset.inboxHost, port: String(preset.inboxPort) },
      outbox: { ...current.outbox, server: preset.outboxHost, port: String(preset.outboxPort) },
    }));
  };

  const updateAddress = (address: string) => {
    setDraft((current) => ({ ...current, address }));
    if (provider !== "choose") return;
    const inferred = inferEmailProvider(address);
    if (inferred !== "choose") chooseProvider(inferred);
  };

  return (
    <Dialog open onOpenChange={(open) => { if (!open) onClose(); }}><DialogContent className="max-h-[90dvh] overflow-y-auto sm:max-w-3xl">
      <DialogHeader><DialogTitle>{channel ? `Email: ${channelTitle(channel)}` : "Connect email"}</DialogTitle><DialogDescription>Link the inbox to receive customer email and the outbox to send replies. Each is saved and verified on its own.</DialogDescription></DialogHeader>
      <div className="grid gap-2 rounded-md bg-muted p-3 text-sm text-secondary-foreground">
        <p><strong>Connect with IMAP and SMTP.</strong> Choose your provider to fill common server settings. The <strong>i</strong> buttons explain how to find the credentials for each direction.</p>
        <p>For Gmail, this form uses a Google app password; it does not yet offer a Google OAuth sign-in. Your normal Google password will not work.</p>
      </div>
      <div className="grid gap-1.5"><Label htmlFor="email-provider">Email provider</Label><Select value={provider} onValueChange={(value) => { chooseProvider(value as EmailProviderId); }}><SelectTrigger id="email-provider"><SelectValue placeholder="Choose a provider" /></SelectTrigger><SelectContent><SelectItem value="choose">Choose a provider…</SelectItem>{EMAIL_PROVIDER_PRESETS.map((preset) => <SelectItem key={preset.id} value={preset.id}>{preset.label}</SelectItem>)}</SelectContent></Select><p className="text-xs text-muted-foreground">Choose the service that hosts this mailbox. A company address can still be hosted by Google or Microsoft.</p></div>
      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
        <div className="grid gap-1.5"><Label htmlFor="email-address">Email address</Label><Input id="email-address" type="email" autoComplete="email" value={draft.address} onChange={(event) => { updateAddress(event.target.value); }} aria-invalid={Boolean(addressError)} required />{addressError ? <p className="text-xs text-destructive" role="alert">{addressError}</p> : <p className="text-xs text-muted-foreground">The address customers write to and replies are sent from.</p>}</div>
        <div className="grid gap-1.5"><Label htmlFor="email-display-name">Display name</Label><Input id="email-display-name" value={draft.name} onChange={(event) => { setDraft((current) => ({ ...current, name: event.target.value })); }} /><p className="text-xs text-muted-foreground">Optional. A friendly name for this mailbox, for example Support.</p></div>
      </div>
      <EmailDirectionStep {...stepProps("inbox")} />
      <EmailDirectionStep {...stepProps("outbox")} />
      <DialogFooter><Button variant="outline" onClick={onClose}>Done</Button></DialogFooter>
    </DialogContent></Dialog>
  );
}
