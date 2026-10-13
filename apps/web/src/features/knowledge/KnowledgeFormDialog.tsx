import { useState, type SubmitEvent } from "react";
import { Button } from "@/shared/ui/Button";
import { Dialog } from "@/shared/ui/Dialog";
import { FormError } from "@/shared/ui/FormError";
import { errorText } from "@/shared/ui/States";
import { useToast } from "@/shared/ui/Toast";
import { useKnowledgeMutations, type KnowledgeItem } from "./api";
import { EMPTY_FORM, formFromItem, toInput, validateForm, type KnowledgeFormErrors, type KnowledgeFormValues } from "./knowledgeForm";
import { KnowledgeFormFields } from "./KnowledgeFormFields";
import styles from "./KnowledgeFormDialog.module.css";

/** What the form is for: a new fact, editing a draft, or the next version of an existing fact. */
export type FormTarget = { mode: "create" } | { mode: "edit"; item: KnowledgeItem } | { mode: "version"; item: KnowledgeItem };


export function KnowledgeFormDialog({ target, onClose }: { target: FormTarget | null; onClose: () => void }) {
  return (
    <Dialog
      open={target !== null}
      title={target ? dialogTitle(target) : ""}
      description="Drafts are private to your team. The reply assistant may cite a fact only after it is published."
      width="lg"
      onClose={onClose}
    >
      {target ? <KnowledgeForm key={formKey(target)} target={target} onDone={onClose} /> : null}
    </Dialog>
  );
}

function KnowledgeForm({ target, onDone }: { target: FormTarget; onDone: () => void }) {
  const { create, update } = useKnowledgeMutations();
  const toast = useToast();
  const [values, setValues] = useState<KnowledgeFormValues>(target.mode === "create" ? EMPTY_FORM : formFromItem(target.item));
  const [errors, setErrors] = useState<KnowledgeFormErrors>({});
  const mutation = target.mode === "edit" ? update : create;

  function submit(event: SubmitEvent) {
    event.preventDefault();
    const found = validateForm(values);
    setErrors(found);
    if (Object.keys(found).length) return;
    const input = toInput(values);
    const options = { onSuccess: () => { toast.success(target.mode === "edit" ? "Draft saved" : "Draft created"); onDone(); } };
    if (target.mode === "edit") update.mutate({ itemId: target.item.id, body: input }, options);
    else create.mutate(target.mode === "version" ? { ...input, supersedes_id: target.item.id } : input, options);
  }

  return (
    <form className={styles.form} onSubmit={submit} noValidate>
      <KnowledgeFormFields values={values} errors={errors} onChange={setValues} />
      {mutation.isError ? (
        <FormError>
          {errorText(mutation.error)}
        </FormError>
      ) : null}
      <div className={styles.footer}>
        <Button onClick={onDone} disabled={mutation.isPending}>
          Cancel
        </Button>
        <Button type="submit" variant="primary" pending={mutation.isPending}>
          {target.mode === "edit" ? "Save draft" : "Save as draft"}
        </Button>
      </div>
    </form>
  );
}

function dialogTitle(target: FormTarget): string {
  if (target.mode === "create") return "New knowledge";
  if (target.mode === "edit") return `Edit draft v${target.item.version}`;
  return `New version of “${target.item.title}” (v${target.item.version + 1})`;
}

function formKey(target: FormTarget): string {
  return target.mode === "create" ? "create" : `${target.mode}:${target.item.id}`;
}
