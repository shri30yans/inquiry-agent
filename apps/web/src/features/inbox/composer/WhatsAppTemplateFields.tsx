import type { Dispatch } from "react";
import { useWhatsAppTemplates } from "@/features/templates/api";
import { SelectField, TextField } from "@/shared/ui/Field";
import { TEMPLATE_PARAMETER_MAX_LENGTH, type ComposerAction, type ComposerState } from "./composerState";
import styles from "./Composer.module.css";

interface WhatsAppTemplateFieldsProps {
  state: ComposerState;
  dispatch: Dispatch<ComposerAction>;
  /** Templates are approved per WhatsApp account; only this conversation's account applies. */
  accountId: string;
  freeTextAllowed: boolean;
}

/** Chooses between a free-text reply and an approved template with its body variables. */
export function WhatsAppTemplateFields({ state, dispatch, accountId, freeTextAllowed }: WhatsAppTemplateFieldsProps) {
  const templates = useWhatsAppTemplates();
  const available = (templates.data ?? []).filter((template) => template.account_id === accountId);

  return (
    <div className={styles.fieldStack}>
      <SelectField
        label="Reply type"
        value={state.template?.id ?? ""}
        hint={
          templates.isError
            ? "Approved templates could not be loaded."
            : available.length === 0 && templates.isSuccess
              ? "No approved templates for this number yet. A template is needed to message customers outside WhatsApp’s 24-hour window."
              : undefined
        }
        onChange={(event) => {
          dispatch({ type: "selectWhatsAppTemplate", template: available.find((item) => item.id === event.target.value) ?? null });
        }}
      >
        <option value="" disabled={!freeTextAllowed}>Free-text reply</option>
        {available.map((template) => (
          <option key={template.id} value={template.id}>
            Template: {template.label} ({template.language})
          </option>
        ))}
      </SelectField>
      {state.template && state.templateParameters.length === 0 ? <p className={styles.note}>This template has no variables.</p> : null}
      {state.templateParameters.map((value, index) => (
        <TextField
          // Variables are positional; the index is their identity.
          key={index}
          label={`Variable {{${index + 1}}}`}
          value={value}
          maxLength={TEMPLATE_PARAMETER_MAX_LENGTH}
          autoComplete="off"
          onChange={(event) => {
            dispatch({ type: "setTemplateParameter", index, value: event.target.value });
          }}
        />
      ))}
    </div>
  );
}
