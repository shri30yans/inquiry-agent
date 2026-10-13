import { useId, useState, type SubmitEvent } from "react";
import { Button } from "@/shared/ui/Button";
import { Dialog } from "@/shared/ui/Dialog";
import { SelectField, TextField } from "@/shared/ui/Field";
import { errorText } from "@/shared/ui/States";
import { useToast } from "@/shared/ui/Toast";
import { useSavedViews, type SavedViewFilters, type SavedViewScope, type SavedViewVisibility } from "./api";
import styles from "./SaveViewDialog.module.css";

const NAME_MAX_LENGTH = 100;

interface SaveViewDialogProps {
  open: boolean;
  scope: SavedViewScope;
  filters: SavedViewFilters;
  canShare: boolean;
  /** What the view will remember, e.g. "the current stage and search filters". */
  summary: string;
  onClose: () => void;
  onSaved?: ((viewId: string) => void) | undefined;
}

/** Names the current filters and saves them, privately or for the whole workspace. */
export function SaveViewDialog({ open, scope, filters, canShare, summary, onClose, onSaved }: SaveViewDialogProps) {
  const { create } = useSavedViews(scope);
  const toast = useToast();
  const formId = useId();

  const close = () => {
    create.reset();
    onClose();
  };

  const save = (name: string, visibility: SavedViewVisibility) => {
    create.mutate(
      { name, visibility, filters },
      {
        onSuccess: ({ id }) => {
          toast.success(`Saved view “${name}”`);
          close();
          onSaved?.(id);
        },
      },
    );
  };

  return (
    <Dialog
      open={open}
      title="Save view"
      description={`Saves ${summary} so you can return to them in one step.`}
      onClose={close}
      footer={
        <>
          <Button onClick={close}>Cancel</Button>
          <Button variant="primary" type="submit" form={formId} pending={create.isPending}>
            Save view
          </Button>
        </>
      }
    >
      <SaveViewForm id={formId} canShare={canShare} serverError={create.isError ? errorText(create.error) : undefined} onSave={save} />
    </Dialog>
  );
}

interface SaveViewFormProps {
  id: string;
  canShare: boolean;
  serverError: string | undefined;
  onSave: (name: string, visibility: SavedViewVisibility) => void;
}

/** Dialog only renders its body while open, so every opening starts blank. */
function SaveViewForm({ id, canShare, serverError, onSave }: SaveViewFormProps) {
  const [name, setName] = useState("");
  const [visibility, setVisibility] = useState<SavedViewVisibility>("personal");
  const [nameError, setNameError] = useState<string>();

  const submit = (event: SubmitEvent<HTMLFormElement>) => {
    event.preventDefault();
    const trimmed = name.trim();
    if (!trimmed) {
      setNameError("Name this view.");
      return;
    }
    onSave(trimmed, visibility);
  };

  return (
    <form id={id} className={styles.form} onSubmit={submit} noValidate>
      <TextField
        label="View name"
        value={name}
        maxLength={NAME_MAX_LENGTH}
        required
        autoFocus
        error={nameError ?? serverError}
        onChange={(event) => {
          setName(event.target.value);
          setNameError(undefined);
        }}
      />
      {canShare ? (
        <SelectField
          label="Who can use this view?"
          value={visibility}
          onChange={(event) => {
            setVisibility(event.target.value === "shared" ? "shared" : "personal");
          }}
        >
          <option value="personal">Only me</option>
          <option value="shared">Everyone in this workspace</option>
        </SelectField>
      ) : null}
    </form>
  );
}
