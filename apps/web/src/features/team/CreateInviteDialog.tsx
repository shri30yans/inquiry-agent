import { useState, type SubmitEvent } from "react";
import { Check, Copy } from "lucide-react";
import type { Role } from "@/features/session/api";
import { Button } from "@/shared/ui/Button";
import { Dialog } from "@/shared/ui/Dialog";
import { SelectField, TextField } from "@/shared/ui/Field";
import { errorText } from "@/shared/ui/States";
import { dateTime } from "@/shared/lib/format";
import { roleDescriptions, roleLabels, useTeamMutations, type CreatedInviteLink } from "./api";
import styles from "./Team.module.css";

const NOTE_LIMIT = 200;

interface CreateInviteDialogProps {
  open: boolean;
  workspaceName: string;
  onClose: () => void;
}

/** Creates an invite link and shows it once, with what it grants and until when. */
export function CreateInviteDialog({ open, workspaceName, onClose }: CreateInviteDialogProps) {
  const { createLink } = useTeamMutations();
  const [role, setRole] = useState<Role>("agent");
  const [created, setCreated] = useState<CreatedInviteLink | null>(null);

  function close() {
    setCreated(null);
    setRole("agent");
    createLink.reset();
    onClose();
  }

  function handleSubmit(event: SubmitEvent<HTMLFormElement>) {
    event.preventDefault();
    const note = new FormData(event.currentTarget).get("note");
    createLink.mutate({ role, note: typeof note === "string" ? note.trim() : "" }, { onSuccess: setCreated });
  }

  if (created) {
    return (
      <Dialog open={open} title="Share this invite link" onClose={close} footer={<Button variant="primary" onClick={close}>Done</Button>}>
        <p>
          Anyone with this link can join <strong>{workspaceName}</strong> as {roleLabels[created.role].toLowerCase()} until{" "}
          {dateTime(created.expires_at)}. It works once. Send it privately; it won't be shown again.
        </p>
        <CopyableLink url={created.url} />
      </Dialog>
    );
  }

  return (
    <Dialog
      open={open}
      title="Invite a teammate"
      description="Create a one-time link to share with them. Inquiry doesn't send invitation emails."
      onClose={close}
      footer={
        <>
          <Button onClick={close}>Cancel</Button>
          <Button type="submit" form="create-invite" variant="primary" pending={createLink.isPending}>
            Create link
          </Button>
        </>
      }
    >
      <form id="create-invite" className={styles.form} onSubmit={handleSubmit}>
        <SelectField
          label="Role"
          value={role}
          hint={roleDescriptions[role]}
          onChange={(event) => {
            const next = (["agent", "admin", "owner"] as const).find((candidate) => candidate === event.target.value);
            if (next) setRole(next);
          }}
        >
          <option value="agent">{roleLabels.agent}</option>
          <option value="admin">{roleLabels.admin}</option>
          <option value="owner">{roleLabels.owner}</option>
        </SelectField>
        <TextField label="Who is it for? (optional)" name="note" maxLength={NOTE_LIMIT} placeholder="Front desk, Rahul" hint="Only you and other owners see this." />
        {createLink.isError ? (
          <p className={styles.error} role="alert">
            {errorText(createLink.error)}
          </p>
        ) : null}
      </form>
    </Dialog>
  );
}

function CopyableLink({ url }: { url: string }) {
  const [copied, setCopied] = useState(false);
  return (
    <div className={styles.copyRow}>
      <input className={styles.copyInput} readOnly value={url} aria-label="Invite link" onFocus={(event) => { event.currentTarget.select(); }} />
      <Button
        icon={copied ? <Check size={16} aria-hidden /> : <Copy size={16} aria-hidden />}
        onClick={() => {
          void navigator.clipboard.writeText(url).then(() => { setCopied(true); });
        }}
      >
        {copied ? "Copied" : "Copy"}
      </Button>
    </div>
  );
}
