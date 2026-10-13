import { useState, type SubmitEvent } from "react";
import { Link } from "react-router";
import { useWorkspacePath } from "@/features/session/workspace";
import { Button } from "@/shared/ui/Button";
import { Dialog } from "@/shared/ui/Dialog";
import { FormError } from "@/shared/ui/FormError";
import { errorText } from "@/shared/ui/States";
import { useToast } from "@/shared/ui/Toast";
import { useCreateLead, useUpdateLead, type Lead } from "./api";
import { ConversationPicker } from "./ConversationPicker";
import { conversationLabel } from "./leadDisplay";
import { draftFromLead, emptyDraft, toLeadUpdate, toNewLead, validateDraft, type LeadDraft, type LeadDraftErrors } from "./leadForm";
import { LeadFormFields } from "./LeadFormFields";
import styles from "./forms.module.css";

interface LeadEditorProps {
  /** The lead to edit, or null to create one. */
  lead: Lead | null;
  onClose: () => void;
}

const FORM_ID = "lead-form";

/** Create or edit dialog. Mount it with a key per lead so the draft starts fresh. */
export function LeadEditor({ lead: openedLead, onClose }: LeadEditorProps) {
  // Edits are compared with the lead as it was when the dialog opened, so a
  // background refresh cannot hide another session's change from the 409 check.
  const [lead] = useState(openedLead);
  const path = useWorkspacePath();
  const toast = useToast();
  const create = useCreateLead();
  const update = useUpdateLead();
  const [draft, setDraft] = useState<LeadDraft>(() => (lead ? draftFromLead(lead) : emptyDraft()));
  const [errors, setErrors] = useState<LeadDraftErrors>({});
  const [formError, setFormError] = useState("");
  const pending = create.isPending || update.isPending;

  const change = (next: Partial<LeadDraft>) => {
    setDraft((current) => ({ ...current, ...next }));
  };

  const fail = (cause: unknown) => {
    setFormError(errorText(cause));
  };

  const submit = (event: SubmitEvent<HTMLFormElement>) => {
    event.preventDefault();
    const found = validateDraft(draft);
    setErrors(found);
    setFormError("");
    if (Object.keys(found).length > 0) return;

    if (!lead) {
      create.mutate(toNewLead(draft), {
        onSuccess: (created) => {
          toast.success(`Created lead “${created.title}”`);
          onClose();
        },
        onError: fail,
      });
      return;
    }
    const patch = toLeadUpdate(lead, draft);
    if (!patch) {
      onClose();
      return;
    }
    update.mutate(
      { lead, update: patch },
      {
        onSuccess: (saved) => {
          toast.success(`Saved lead “${saved.title}”`);
          onClose();
        },
        onError: fail,
      },
    );
  };

  return (
    <Dialog
      open
      width="lg"
      title={lead ? "Edit lead" : "New lead"}
      description={lead ? "Update the stage, owner, value or follow-up." : "Track an opportunity separately from the conversation it came from."}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>Cancel</Button>
          <Button variant="primary" type="submit" form={FORM_ID} pending={pending}>
            {lead ? "Save lead" : "Create lead"}
          </Button>
        </>
      }
    >
      <form id={FORM_ID} className={styles.form} onSubmit={submit} noValidate>
        <LeadFormFields draft={draft} errors={errors} ownerName={lead?.owner_name ?? ""} onChange={change} />
        {lead ? (
          <LinkedConversation lead={lead} inboxPath={lead.conversation_id ? path("inbox", lead.conversation_id) : ""} />
        ) : (
          <ConversationPicker value={draft.conversation_id} onChange={(conversation_id) => { change({ conversation_id }); }} />
        )}
        {formError ? (
          <FormError>
            {formError}
          </FormError>
        ) : null}
      </form>
    </Dialog>
  );
}

function LinkedConversation({ lead, inboxPath }: { lead: Lead; inboxPath: string }) {
  return (
    <div className={styles.fieldset}>
      <p className={styles.legend}>Related conversation</p>
      {inboxPath ? <Link to={inboxPath}>Open “{conversationLabel(lead)}” in the inbox</Link> : <p className={styles.muted}>Not linked to a conversation. A link can only be set when the lead is created.</p>}
    </div>
  );
}
