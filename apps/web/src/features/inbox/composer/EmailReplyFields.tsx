import type { Dispatch } from "react";
import { useEmailReplyTemplates, type EmailReplyTemplate } from "@/features/templates/api";
import { SelectField, TextField } from "@/shared/ui/Field";
import { defaultReplySubject, type ComposerAction, type ComposerState } from "./composerState";
import styles from "./Composer.module.css";

interface EmailReplyFieldsProps {
  state: ComposerState;
  dispatch: Dispatch<ComposerAction>;
  conversationSubject: string;
}

/** The subject line for an email reply, plus saved reply snippets when the workspace has any. */
export function EmailReplyFields({ state, dispatch, conversationSubject }: EmailReplyFieldsProps) {
  const templates = useEmailReplyTemplates();
  const fallback = defaultReplySubject(conversationSubject);
  const items = templates.data ?? [];
  const showPicker = items.length > 0 || templates.isError;

  return (
    <div className={showPicker ? styles.fieldRow : styles.fieldStack}>
      {showPicker ? <SavedReplyPicker items={items} failed={templates.isError} value={state.emailTemplateId} dispatch={dispatch} /> : null}
      <TextField
        label="Subject"
        value={state.subject}
        placeholder={fallback ? `${fallback} (used when left blank)` : "Subject"}
        onChange={(event) => {
          dispatch({ type: "setSubject", subject: event.target.value });
        }}
      />
    </div>
  );
}

interface SavedReplyPickerProps {
  items: EmailReplyTemplate[];
  failed: boolean;
  value: string;
  dispatch: Dispatch<ComposerAction>;
}

/** Choosing a saved reply replaces the subject and message with an editable copy. */
function SavedReplyPicker({ items, failed, value, dispatch }: SavedReplyPickerProps) {
  return (
    <SelectField
      label="Saved reply"
      value={value}
      disabled={items.length === 0}
      hint={failed ? "Saved replies could not be loaded." : undefined}
      onChange={(event) => {
        const template = items.find((item) => item.id === event.target.value);
        if (template) dispatch({ type: "useEmailTemplate", template });
      }}
    >
      <option value="" disabled>
        Insert a saved reply
      </option>
      {items.map((template) => (
        <option key={template.id} value={template.id}>
          {template.label}
        </option>
      ))}
    </SelectField>
  );
}
