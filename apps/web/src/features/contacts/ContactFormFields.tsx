import { TextAreaField, TextField } from "@/shared/ui/Field";
import type { ContactDraft, ContactDraftErrors } from "./contactForm";
import { CustomFieldsEditor } from "./CustomFieldsEditor";
import styles from "./forms.module.css";

interface ContactFormFieldsProps {
  draft: ContactDraft;
  errors: ContactDraftErrors;
  creating: boolean;
  onChange: (change: Partial<ContactDraft>) => void;
}

export function ContactFormFields({ draft, errors, creating, onChange }: ContactFormFieldsProps) {
  return (
    <>
      <div className={styles.row}>
        <TextField
          label="Name"
          value={draft.display_name}
          maxLength={160}
          autoFocus
          placeholder="Jordan Lee"
          error={errors.display_name}
          hint="A name, a company, or both."
          onChange={(event) => { onChange({ display_name: event.target.value }); }}
        />
        <TextField label="Company" value={draft.company} maxLength={160} placeholder="Acme Co." onChange={(event) => { onChange({ company: event.target.value }); }} />
      </div>
      <div className={styles.row}>
        <TextField
          label="Email"
          type="email"
          value={draft.email}
          maxLength={320}
          disabled={!creating}
          placeholder="jordan@example.com"
          error={errors.email}
          onChange={(event) => { onChange({ email: event.target.value }); }}
        />
        <TextField
          label="Phone"
          type="tel"
          value={draft.phone}
          disabled={!creating}
          placeholder="+14155552671"
          error={errors.phone}
          hint={creating ? "International format, starting with +." : undefined}
          onChange={(event) => { onChange({ phone: event.target.value }); }}
        />
      </div>
      {creating ? null : <p className={styles.note}>Email and phone cannot be changed after a contact is created.</p>}
      <TextField
        label="Tags"
        value={draft.tags}
        placeholder="customer, priority"
        hint="Separate tags with commas."
        error={errors.tags}
        onChange={(event) => { onChange({ tags: event.target.value }); }}
      />
      <TextAreaField
        label="Notes"
        value={draft.notes}
        maxLength={5000}
        rows={3}
        placeholder="Useful context for the team"
        onChange={(event) => { onChange({ notes: event.target.value }); }}
      />
      <CustomFieldsEditor rows={draft.fields} error={errors.fields} onChange={(fields) => { onChange({ fields }); }} />
    </>
  );
}
