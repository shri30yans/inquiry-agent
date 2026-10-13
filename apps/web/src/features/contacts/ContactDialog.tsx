import { useState, type SubmitEvent } from "react";
import { Button } from "@/shared/ui/Button";
import { Dialog } from "@/shared/ui/Dialog";
import { FormError } from "@/shared/ui/FormError";
import { errorText } from "@/shared/ui/States";
import { useToast } from "@/shared/ui/Toast";
import { useCreateContact, useUpdateContact, type ContactDetail } from "./api";
import { contactName, draftFromContact, emptyContactDraft, toContactInput, validateContactDraft, type ContactDraft, type ContactDraftErrors } from "./contactForm";
import { ContactFormFields } from "./ContactFormFields";
import styles from "./forms.module.css";

interface ContactDialogProps {
  /** The contact to edit, or null to add one. */
  contact: ContactDetail | null;
  onClose: () => void;
  /** Called with the new contact's id after it is created. */
  onCreated: (id: string) => void;
}

const FORM_ID = "contact-form";

/** Add or edit a contact. Mount with a key per contact so the draft starts fresh. */
export function ContactDialog({ contact, onClose, onCreated }: ContactDialogProps) {
  const creating = contact === null;
  const toast = useToast();
  const create = useCreateContact();
  const update = useUpdateContact(contact?.id ?? "");
  const [draft, setDraft] = useState<ContactDraft>(() => (contact ? draftFromContact(contact) : emptyContactDraft()));
  const [errors, setErrors] = useState<ContactDraftErrors>({});
  const [formError, setFormError] = useState("");

  const change = (next: Partial<ContactDraft>) => {
    setDraft((current) => ({ ...current, ...next }));
  };

  const submit = (event: SubmitEvent<HTMLFormElement>) => {
    event.preventDefault();
    const found = validateContactDraft(draft, creating);
    setErrors(found);
    setFormError("");
    if (Object.keys(found).length > 0) return;

    const input = toContactInput(draft, creating);
    const fail = (cause: unknown) => {
      setFormError(errorText(cause));
    };
    if (creating) {
      create.mutate(input, {
        onSuccess: ({ id }) => {
          toast.success(`Added contact “${contactName(input)}”`);
          onCreated(id);
        },
        onError: fail,
      });
    } else {
      update.mutate(input, {
        onSuccess: () => {
          toast.success(`Saved contact “${contactName(input)}”`);
          onClose();
        },
        onError: fail,
      });
    }
  };

  return (
    <Dialog
      open
      width="lg"
      title={creating ? "Add contact" : "Edit contact"}
      description="A profile keeps a person's or company's contact methods, tags, notes and custom fields in one place."
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>Cancel</Button>
          <Button variant="primary" type="submit" form={FORM_ID} pending={create.isPending || update.isPending}>
            {creating ? "Add contact" : "Save contact"}
          </Button>
        </>
      }
    >
      <form id={FORM_ID} className={styles.form} onSubmit={submit} noValidate>
        <ContactFormFields draft={draft} errors={errors} creating={creating} onChange={change} />
        {formError ? (
          <FormError>
            {formError}
          </FormError>
        ) : null}
      </form>
    </Dialog>
  );
}
