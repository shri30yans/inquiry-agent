import { useId, useState, type SyntheticEvent } from "react";
import { Link } from "react-router";
import { Badge } from "@/shared/ui/Badge";
import { Button } from "@/shared/ui/Button";
import { Dialog } from "@/shared/ui/Dialog";
import { TextField } from "@/shared/ui/Field";
import { errorText } from "@/shared/ui/States";
import { useToast } from "@/shared/ui/Toast";
import { useWorkspacePath } from "@/features/session/workspace";
import { useConnectWhatsApp, useVerifyChannel, type Channel } from "./api";
import { ConnectionErrorMessage } from "./ConnectionErrorMessage";
import { accountStatusLabel, channelTitle } from "./status";
import { toWhatsAppInput, validateWhatsApp, whatsAppDraftFrom, type WhatsAppDraft, type WhatsAppFieldErrors } from "./whatsAppForm";
import styles from "./ChannelDialog.module.css";

interface WhatsAppChannelDialogProps {
  channel: Channel | undefined;
  onClose: () => void;
  onSaved: (id: string) => void;
}

export function WhatsAppChannelDialog({ channel, onClose, onSaved }: WhatsAppChannelDialogProps) {
  const formId = useId();
  const toast = useToast();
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
        onError: (error) => { setFailure(errorText(error)); },
      },
    );
  };

  const verifySaved = (account: Channel) => {
    setFailure(undefined);
    verify.mutate(
      { accountId: account.id },
      {
        onSuccess: () => { toast.success("WhatsApp verified"); },
        onError: (error) => { setFailure(errorText(error)); },
      },
    );
  };

  return (
    <Dialog
      open
      width="lg"
      title={channel ? `WhatsApp: ${channelTitle(channel)}` : "Connect WhatsApp"}
      description="Connect a WhatsApp Business number through Meta's WhatsApp Cloud API."
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>Close</Button>
          {channel ? (
            <Button onClick={() => { verifySaved(channel); }} pending={verify.isPending} disabled={busy}>
              Verify saved settings
            </Button>
          ) : null}
          <Button type="submit" form={formId} variant="primary" pending={connect.isPending} disabled={busy}>
            Save and verify
          </Button>
        </>
      }
    >
      {channel ? <CurrentStatus channel={channel} /> : null}
      <WhatsAppNotes />
      <form id={formId} className={styles.columns} onSubmit={submit} noValidate>
        <TextField label="Business phone number" placeholder="+14155552671" value={draft.address} onChange={(event) => { update({ address: event.target.value }); }} error={errors.address} required />
        <TextField label="Display name" value={draft.name} onChange={(event) => { update({ name: event.target.value }); }} hint="Optional, for example Sales WhatsApp." />
        <TextField label="Phone Number ID" inputMode="numeric" value={draft.phoneNumberId} onChange={(event) => { update({ phoneNumberId: event.target.value }); }} error={errors.phoneNumberId} hint="From WhatsApp > API Setup in your Meta app." required />
        <TextField label="WhatsApp Business Account ID" inputMode="numeric" value={draft.wabaId} onChange={(event) => { update({ wabaId: event.target.value }); }} hint="Optional. Used to match incoming webhook events to this number." />
        <TextField
          label="Permanent access token"
          type="password"
          autoComplete="new-password"
          value={draft.accessToken}
          onChange={(event) => { update({ accessToken: event.target.value }); }}
          error={errors.accessToken}
          hint={channel ? "Leave blank to keep the saved token." : "A system user token from Meta Business settings. Stored encrypted and never shown again."}
          required={!channel}
        />
      </form>
      {failure ? <ConnectionErrorMessage message={failure} /> : null}
    </Dialog>
  );
}

function CurrentStatus({ channel }: { channel: Channel }) {
  const status = accountStatusLabel(channel.status);
  return (
    <p>
      Status: <Badge tone={status.tone}>{status.label}</Badge>
    </p>
  );
}

function WhatsAppNotes() {
  const path = useWorkspacePath();
  return (
    <div className={styles.guidance}>
      <p>
        Incoming messages arrive through Meta's webhook. In your Meta app, subscribe the callback URL{" "}
        <code>{`${window.location.origin}/webhooks/whatsapp`}</code> to WhatsApp message events, using the verify token
        your server operator configured. The webhook only works once the server has its WhatsApp app secret and verify
        token set.
      </p>
      <p>
        Message templates are not imported from Meta. Add each approved template by hand under{" "}
        <Link to={path("settings", "whatsapp-templates")}>WhatsApp templates</Link>.
      </p>
    </div>
  );
}
