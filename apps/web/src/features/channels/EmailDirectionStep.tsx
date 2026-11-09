import { useId, useState, type SyntheticEvent } from "react";
import { Info } from "lucide-react";
import { Badge } from "@/shared/ui/badge";
import { Button } from "@/shared/ui/button";
import { Input } from "@/shared/ui/input";
import { Label } from "@/shared/ui/label";
import { errorMessage } from "./errorMessage";
import { toast } from "sonner";
import { useLinkEmailDirection, useVerifyChannel, type EmailDirection } from "./api";
import type { Channel } from "@/shared/api/channelTypes";
import { ConnectionErrorMessage } from "./ConnectionErrorMessage";
import { toEmailInput, validateDirection, type DirectionDraft, type EmailDraft, type EmailFieldErrors } from "./emailForm";
import { EmailProviderHelp, type EmailProviderId } from "./emailProviderGuide";
import { directionStatus, directionStatusLabel, hasSavedSetup } from "./status";

interface DirectionCopy {
  title: string;
  purpose: string;
  serverLabel: string;
  serverPlaceholder: string;
  portHint: string;
}

const copy: Record<EmailDirection, DirectionCopy> = {
  inbox: {
    title: "Inbox",
    purpose: "Receive customer email into the shared inbox.",
    serverLabel: "Incoming mail server (IMAP)",
    serverPlaceholder: "imap.example.com",
    portHint: "Connects with SSL/TLS, usually port 993.",
  },
  outbox: {
    title: "Outbox",
    purpose: "Send replies from this address.",
    serverLabel: "Outgoing mail server (SMTP)",
    serverPlaceholder: "smtp.example.com",
    portHint: "Connects with STARTTLS, usually port 587.",
  },
};

interface EmailDirectionStepProps {
  direction: EmailDirection;
  draft: EmailDraft;
  channel: Channel | undefined;
  provider: EmailProviderId;
  errors: EmailFieldErrors;
  onChange: (values: Partial<DirectionDraft>) => void;
  onErrors: (errors: EmailFieldErrors) => void;
  onSaved: (id: string) => void;
}

/** One independently linked direction of an email account: its server, login and verification. */
export function EmailDirectionStep({ direction, draft, channel, provider, errors, onChange, onErrors, onSaved }: EmailDirectionStepProps) {
  const text = copy[direction];
  const headingId = useId();
  const link = useLinkEmailDirection(direction, onSaved);
  const verify = useVerifyChannel();
  const [failure, setFailure] = useState<string>();
  const [helpOpen, setHelpOpen] = useState(false);
  const values = draft[direction];
  const saved = hasSavedSetup(channel, direction);
  const status = directionStatusLabel(channel ? directionStatus(channel, direction) : "not_connected");

  const submit = (event: SyntheticEvent) => {
    event.preventDefault();
    const nextErrors = validateDirection(draft, direction, !saved);
    onErrors(nextErrors);
    if (Object.keys(nextErrors).length > 0) return;
    setFailure(undefined);
    link.mutate(
      { accountId: channel?.id, input: toEmailInput(draft, direction) },
      {
        onSuccess: () => {
          onChange({ password: "" });
          toast.success(`${text.title} linked and verified`);
        },
        onError: (error) => { setFailure(errorMessage(error)); },
      },
    );
  };

  const verifySaved = () => {
    if (!channel) return;
    setFailure(undefined);
    verify.mutate(
      { accountId: channel.id, direction },
      {
        onSuccess: () => { toast.success(`${text.title} verified`); },
        onError: (error) => { setFailure(errorMessage(error)); },
      },
    );
  };

  return (
    <form className="grid gap-4 rounded-lg border border-border p-4" aria-labelledby={headingId} onSubmit={submit} noValidate>
      <header className="flex items-start justify-between gap-3">
        <div>
          <div className="flex items-center gap-1">
            <h3 id={headingId} className="text-base font-semibold">{text.title}</h3>
            <Button type="button" variant="ghost" size="icon" aria-label={`How to set up ${text.title.toLowerCase()}`}
              aria-expanded={helpOpen}
              aria-controls={`${headingId}-help`}
              onClick={() => { setHelpOpen((open) => !open); }}
            >
              <Info size={16} aria-hidden />
            </Button>
          </div>
          <p className="text-sm text-muted-foreground">{text.purpose}</p>
        </div>
        <Badge variant={status.tone}>{status.label}</Badge>
      </header>
      {helpOpen ? (
        <div id={`${headingId}-help`} className="grid gap-2 rounded-md border border-border bg-muted p-3 text-sm" role="region" aria-label={`${text.title} setup help`}>
          <EmailProviderHelp provider={provider} direction={direction} />
        </div>
      ) : null}
      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
        <Field label={text.serverLabel} value={values.server} placeholder={text.serverPlaceholder} error={errors.server} onChange={(server) => { onChange({ server }); }} />
        <Field label="Port" value={values.port} error={errors.port} hint={text.portHint} onChange={(port) => { onChange({ port }); }} />
        <Field label="Username" value={values.username} placeholder={draft.address} hint="Leave blank to use the email address." onChange={(username) => { onChange({ username }); }} />
        <Field label="Password or app password" type="password" value={values.password} error={errors.password} hint={saved ? "Leave blank to keep the saved password." : "Stored encrypted and never shown again."} onChange={(password) => { onChange({ password }); }} />
      </div>
      {failure ? <ConnectionErrorMessage message={failure} /> : null}
      <div className="flex flex-wrap justify-end gap-2">
        {saved && channel ? (
          <Button onClick={verifySaved} disabled={verify.isPending || link.isPending} aria-busy={verify.isPending}>
            Verify saved settings
          </Button>
        ) : null}
        <Button type="submit" disabled={link.isPending || verify.isPending} aria-busy={link.isPending}>
          {saved ? `Save and verify ${direction}` : `Link ${direction}`}
        </Button>
      </div>
    </form>
  );
}

function Field({ label, value, onChange, hint, error, type = "text", placeholder }: { label: string; value: string; onChange: (value: string) => void; hint?: string; error?: string; type?: string; placeholder?: string }) {
  const id = useId();
  return <div className="grid gap-1.5"><Label htmlFor={id}>{label}</Label><Input id={id} type={type} value={value} placeholder={placeholder} onChange={(event) => { onChange(event.target.value); }} aria-invalid={Boolean(error)} aria-describedby={error ? `${id}-error` : hint ? `${id}-hint` : undefined} /><p id={error ? `${id}-error` : `${id}-hint`} className={error ? "text-xs text-destructive" : "text-xs text-muted-foreground"} role={error ? "alert" : undefined}>{error ?? hint}</p></div>;
}
