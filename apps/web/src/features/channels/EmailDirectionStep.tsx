import { useId, useState, type SyntheticEvent } from "react";
import { Badge } from "@/shared/ui/Badge";
import { Button } from "@/shared/ui/Button";
import { TextField } from "@/shared/ui/Field";
import { errorText } from "@/shared/ui/States";
import { useToast } from "@/shared/ui/Toast";
import { useLinkEmailDirection, useVerifyChannel, type Channel, type EmailDirection } from "./api";
import { ConnectionErrorMessage } from "./ConnectionErrorMessage";
import { toEmailInput, validateDirection, type DirectionDraft, type EmailDraft, type EmailFieldErrors } from "./emailForm";
import { directionStatus, directionStatusLabel, hasSavedSetup } from "./status";
import styles from "./ChannelDialog.module.css";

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
  errors: EmailFieldErrors;
  onChange: (values: Partial<DirectionDraft>) => void;
  onErrors: (errors: EmailFieldErrors) => void;
  onSaved: (id: string) => void;
}

/** One independently linked direction of an email account: its server, login and verification. */
export function EmailDirectionStep({ direction, draft, channel, errors, onChange, onErrors, onSaved }: EmailDirectionStepProps) {
  const text = copy[direction];
  const headingId = useId();
  const toast = useToast();
  const link = useLinkEmailDirection(direction, onSaved);
  const verify = useVerifyChannel();
  const [failure, setFailure] = useState<string>();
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
        onError: (error) => { setFailure(errorText(error)); },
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
        onError: (error) => { setFailure(errorText(error)); },
      },
    );
  };

  return (
    <form className={styles.step} aria-labelledby={headingId} onSubmit={submit} noValidate>
      <header className={styles.stepHeader}>
        <div>
          <h3 id={headingId} className={styles.stepTitle}>{text.title}</h3>
          <p className={styles.stepPurpose}>{text.purpose}</p>
        </div>
        <Badge tone={status.tone}>{status.label}</Badge>
      </header>
      <div className={styles.columns}>
        <TextField
          label={text.serverLabel}
          placeholder={text.serverPlaceholder}
          value={values.server}
          onChange={(event) => { onChange({ server: event.target.value }); }}
          error={errors.server}
          autoComplete="off"
          required
        />
        <TextField
          label="Port"
          inputMode="numeric"
          value={values.port}
          onChange={(event) => { onChange({ port: event.target.value }); }}
          error={errors.port}
          hint={text.portHint}
          required
        />
        <TextField
          label="Username"
          value={values.username}
          onChange={(event) => { onChange({ username: event.target.value }); }}
          placeholder={draft.address}
          hint="Leave blank to use the email address."
          autoComplete="off"
        />
        <TextField
          label="Password or app password"
          type="password"
          value={values.password}
          onChange={(event) => { onChange({ password: event.target.value }); }}
          error={errors.password}
          hint={saved ? "Leave blank to keep the saved password." : "Stored encrypted and never shown again."}
          autoComplete="new-password"
          required={!saved}
        />
      </div>
      {failure ? <ConnectionErrorMessage message={failure} /> : null}
      <div className={styles.stepActions}>
        {saved && channel ? (
          <Button onClick={verifySaved} pending={verify.isPending} disabled={link.isPending}>
            Verify saved settings
          </Button>
        ) : null}
        <Button type="submit" variant="primary" pending={link.isPending} disabled={verify.isPending}>
          {saved ? `Save and verify ${direction}` : `Link ${direction}`}
        </Button>
      </div>
    </form>
  );
}
