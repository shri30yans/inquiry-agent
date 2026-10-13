import { useState, type SyntheticEvent } from "react";
import { Button } from "@/shared/ui/Button";
import { CheckboxField, TextAreaField } from "@/shared/ui/Field";
import { FormError } from "@/shared/ui/FormError";
import { errorText } from "@/shared/ui/States";
import { useToast } from "@/shared/ui/Toast";
import { useSaveAssistantSettings, type AssistantSettings } from "./api";
import { assistantStatus, canToggleDrafts, INSTRUCTIONS_LIMIT, instructionsSize, validateInstructions } from "./assistantRules";
import styles from "./AssistantForm.module.css";

export function AssistantForm({ settings }: { settings: AssistantSettings }) {
  const save = useSaveAssistantSettings();
  const toast = useToast();
  const [enabled, setEnabled] = useState(settings.enabled);
  const [instructions, setInstructions] = useState(settings.instructions);
  const [failure, setFailure] = useState<string>();
  const manage = Boolean(settings.can_manage);
  const instructionsError = validateInstructions(instructions);
  const dirty = enabled !== settings.enabled || instructions.trim() !== settings.instructions;

  const submit = (event: SyntheticEvent) => {
    event.preventDefault();
    if (instructionsError) return;
    setFailure(undefined);
    save.mutate(
      { enabled, instructions },
      {
        onSuccess: (saved) => {
          setInstructions(saved.instructions);
          toast.success("Assistant settings saved");
        },
        onError: (error) => { setFailure(errorText(error)); },
      },
    );
  };

  return (
    <form className={styles.form} onSubmit={submit} noValidate>
      <p className={styles.status} role="status">{assistantStatus(settings)}</p>
      <CheckboxField
        label="Draft replies for new inbound messages"
        hint="Drafts appear in the conversation for a teammate to review. Nothing is sent automatically."
        checked={enabled}
        disabled={!canToggleDrafts(settings, enabled)}
        onChange={(event) => { setEnabled(event.target.checked); }}
      />
      <TextAreaField
        label="Guidance for the assistant"
        rows={7}
        value={instructions}
        readOnly={!manage}
        onChange={(event) => { setInstructions(event.target.value); }}
        placeholder="Describe your business, your tone, and facts the assistant may use. Do not include passwords or other secrets."
        error={instructionsError}
        hint={`${instructionsSize(instructions)} / ${INSTRUCTIONS_LIMIT} characters`}
      />
      {failure ? <FormError>{failure}</FormError> : null}
      {manage ? (
        <div className={styles.actions}>
          <Button type="submit" variant="primary" pending={save.isPending} disabled={!dirty || Boolean(instructionsError)}>
            Save settings
          </Button>
        </div>
      ) : (
        <p className={styles.note}>Only workspace admins and owners can change assistant settings.</p>
      )}
    </form>
  );
}
