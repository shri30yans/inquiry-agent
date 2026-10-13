import { useState } from "react";
import { Button } from "@/shared/ui/Button";
import { Dialog } from "@/shared/ui/Dialog";
import { TextField } from "@/shared/ui/Field";
import type { Channel, EmailDirection } from "./api";
import { emailDraftFrom, type DirectionDraft, type EmailFieldErrors } from "./emailForm";
import { EmailDirectionStep } from "./EmailDirectionStep";
import { channelTitle } from "./status";
import styles from "./ChannelDialog.module.css";

interface EmailChannelDialogProps {
  /** The account being edited; undefined while connecting a new one. */
  channel: Channel | undefined;
  onClose: () => void;
  onSaved: (id: string) => void;
}

const noErrors: Record<EmailDirection, EmailFieldErrors> = { inbox: {}, outbox: {} };

export function EmailChannelDialog({ channel, onClose, onSaved }: EmailChannelDialogProps) {
  const [draft, setDraft] = useState(() => emailDraftFrom(channel));
  const [errors, setErrors] = useState(noErrors);
  const addressError = errors.inbox.address ?? errors.outbox.address;

  const updateDirection = (direction: EmailDirection, values: Partial<DirectionDraft>) => {
    setDraft((current) => ({ ...current, [direction]: { ...current[direction], ...values } }));
  };

  const stepProps = (direction: EmailDirection) => ({
    direction,
    draft,
    channel,
    errors: errors[direction],
    onChange: (values: Partial<DirectionDraft>) => { updateDirection(direction, values); },
    onErrors: (next: EmailFieldErrors) => { setErrors((current) => ({ ...current, [direction]: next })); },
    onSaved,
  });

  return (
    <Dialog
      open
      width="lg"
      title={channel ? `Email: ${channelTitle(channel)}` : "Connect email"}
      description="Link the inbox to receive customer email and the outbox to send replies. Each is saved and verified on its own."
      onClose={onClose}
      footer={<Button onClick={onClose}>Done</Button>}
    >
      <div className={styles.guidance}>
        <p>
          Inquiry connects to your mailbox with standard mail access: IMAP to receive and SMTP to send. There is no
          native Gmail or Microsoft 365 sign-in.
        </p>
        <p>
          Your provider must allow IMAP and SMTP access. If the account uses two-step verification, create an app
          password and use it below.
        </p>
        <p>
          Once the inbox is verified, new mail is fetched on a regular schedule. Anyone on the team can select Sync now
          on the channel list to fetch it straight away.
        </p>
      </div>
      <div className={styles.columns}>
        <TextField
          label="Email address"
          type="email"
          autoComplete="email"
          value={draft.address}
          onChange={(event) => { setDraft((current) => ({ ...current, address: event.target.value })); }}
          error={addressError}
          hint="The address customers write to and replies are sent from."
          required
        />
        <TextField
          label="Display name"
          value={draft.name}
          onChange={(event) => { setDraft((current) => ({ ...current, name: event.target.value })); }}
          hint="Optional. A friendly name for this mailbox, for example Support."
        />
      </div>
      <EmailDirectionStep {...stepProps("inbox")} />
      <EmailDirectionStep {...stepProps("outbox")} />
    </Dialog>
  );
}
