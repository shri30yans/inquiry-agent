import { useId, useState, type SyntheticEvent } from "react";
import { Link } from "react-router";
import { Badge } from "@/shared/ui/badge";
import { Button } from "@/shared/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/shared/ui/dialog";
import { Input } from "@/shared/ui/input";
import { Label } from "@/shared/ui/label";
import { errorMessage } from "./errorMessage";
import { toast } from "sonner";
import { useAccountPath } from "@/features/session/workspace";
import { useConnectWhatsApp, useVerifyChannel } from "./api";
import type { Channel } from "@/shared/api/channelTypes";
import { ConnectionErrorMessage } from "./ConnectionErrorMessage";
import { accountStatusLabel, channelTitle } from "./status";
import { toWhatsAppInput, validateWhatsApp, whatsAppDraftFrom, type WhatsAppDraft, type WhatsAppFieldErrors } from "./whatsAppForm";

interface WhatsAppChannelDialogProps {
  channel: Channel | undefined;
  onClose: () => void;
  onSaved: (id: string) => void;
}

export function WhatsAppChannelDialog({ channel, onClose, onSaved }: WhatsAppChannelDialogProps) {
  const formId = useId();
  const connect = useConnectWhatsApp(onSaved);
  const verify = useVerifyChannel();
  const [draft, setDraft] = useState(() => whatsAppDraftFrom(channel));
  const [errors, setErrors] = useState<WhatsAppFieldErrors>({});
  const [failure, setFailure] = useState<string>();
  const busy = connect.isPending || verify.isPending;
  const update = (values: Partial<WhatsAppDraft>) => {
    setDraft((current) => ({ ...current, ...values }));
  };

  const submit = (event: SyntheticEvent) => {
    event.preventDefault();
    const nextErrors = validateWhatsApp(draft, !channel);
    setErrors(nextErrors);
    if (Object.keys(nextErrors).length > 0) return;
    setFailure(undefined);
    connect.mutate(
      { accountId: channel?.id, input: toWhatsAppInput(draft, channel) },
      {
        onSuccess: () => {
          update({ accessToken: "" });
          toast.success("WhatsApp connected and verified");
        },
        onError: (error) => { setFailure(errorMessage(error)); },
      },
    );
  };

  const verifySaved = (account: Channel) => {
    setFailure(undefined);
    verify.mutate(
      { accountId: account.id },
      {
        onSuccess: () => { toast.success("WhatsApp verified"); },
        onError: (error) => { setFailure(errorMessage(error)); },
      },
    );
  };

  return (
    <Dialog open onOpenChange={(open) => { if (!open) onClose(); }}><DialogContent className="max-h-[90dvh] overflow-y-auto sm:max-w-2xl">
      <DialogHeader><DialogTitle>{channel ? `WhatsApp: ${channelTitle(channel)}` : "Connect WhatsApp"}</DialogTitle><DialogDescription>Connect a WhatsApp Business number through Meta&apos;s WhatsApp Cloud API.</DialogDescription></DialogHeader>
      {channel ? <CurrentStatus channel={channel} /> : null}
      <WhatsAppNotes />
      <form id={formId} className="grid grid-cols-1 gap-4 sm:grid-cols-2" onSubmit={submit} noValidate>
        <Field id={`${formId}-address`} label="Business phone number" value={draft.address} onChange={(address) => { update({ address }); }} error={errors.address} placeholder="+14155552671" />
        <Field id={`${formId}-display-name`} label="Display name" value={draft.name} onChange={(name) => { update({ name }); }} hint="Optional, for example Sales WhatsApp." />
        <Field id={`${formId}-phone-id`} label="Phone Number ID" value={draft.phoneNumberId} onChange={(phoneNumberId) => { update({ phoneNumberId }); }} error={errors.phoneNumberId} hint="From WhatsApp > API Setup in your Meta app." inputMode="numeric" />
        <Field id={`${formId}-waba-id`} label="WhatsApp Business Account ID" value={draft.wabaId} onChange={(wabaId) => { update({ wabaId }); }} hint="Optional. Used to match incoming webhook events to this number." inputMode="numeric" />
        <Field id={`${formId}-token`} label="Permanent access token" type="password" autoComplete="new-password" value={draft.accessToken} onChange={(accessToken) => { update({ accessToken }); }} error={errors.accessToken} hint={channel ? "Leave blank to keep the saved token." : "A system user token from Meta Business settings. Stored encrypted and never shown again."} />
      </form>
      {failure ? <ConnectionErrorMessage message={failure} /> : null}
      <DialogFooter><Button variant="outline" onClick={onClose}>Close</Button>{channel ? <Button onClick={() => { verifySaved(channel); }} disabled={busy} aria-busy={verify.isPending}>Verify saved settings</Button> : null}<Button type="submit" form={formId} disabled={busy} aria-busy={connect.isPending}>Save and verify</Button></DialogFooter>
    </DialogContent></Dialog>
  );
}

function CurrentStatus({ channel }: { channel: Channel }) {
  const status = accountStatusLabel(channel.status);
  return (
    <div className="flex items-center gap-2 text-sm">
      Status: <Badge variant={status.tone}>{status.label}</Badge>
    </div>
  );
}

function WhatsAppNotes() {
  const path = useAccountPath();
  return (
    <div className="grid gap-2 rounded-md bg-muted p-3 text-sm text-secondary-foreground">
      <p>
        Incoming messages arrive through Meta's webhook. In your Meta app, subscribe the callback URL{" "}
        <code>{`${window.location.origin}/webhooks/whatsapp`}</code> to WhatsApp message events, using the verify token
        your server operator configured. The webhook only works once the server has its WhatsApp app secret and verify
        token set.
      </p>
      <p>
        Message templates are not imported from Meta. Add each approved template by hand under{" "}
        <Link to={path("assistant", "replies")}>Replies</Link>.
      </p>
    </div>
  );
}

function Field({ id, label, value, onChange, error, hint, type = "text", placeholder, autoComplete, inputMode }: { id: string; label: string; value: string; onChange: (value: string) => void; error?: string; hint?: string; type?: string; placeholder?: string; autoComplete?: string; inputMode?: "numeric" }) {
  return <div className="grid gap-1.5"><Label htmlFor={id}>{label}</Label><Input id={id} type={type} value={value} onChange={(event) => { onChange(event.target.value); }} aria-invalid={Boolean(error)} placeholder={placeholder} autoComplete={autoComplete} inputMode={inputMode} />{error ? <p className="text-xs text-destructive" role="alert">{error}</p> : hint ? <p className="text-xs text-muted-foreground">{hint}</p> : null}</div>;
}
