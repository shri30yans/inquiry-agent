import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { toast } from "sonner";
import { Button } from "@/shared/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/shared/ui/dialog";
import { Form } from "@/shared/ui/form";
import { useKnowledgeMutations, type KnowledgeItem } from "./api";
import { EMPTY_FORM, formFromItem, knowledgeFormSchema, toInput, type KnowledgeFormValues } from "./knowledgeForm";
import { KnowledgeFormFields } from "./KnowledgeFormFields";

export type FormTarget = { mode: "create" } | { mode: "edit"; item: KnowledgeItem } | { mode: "version"; item: KnowledgeItem };
export function KnowledgeFormDialog({ target, onClose }: { target: FormTarget | null; onClose: () => void }) {
  return <Dialog open={target !== null} onOpenChange={(open) => { if (!open) onClose(); }}><DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-2xl"><DialogHeader><DialogTitle>{target ? dialogTitle(target) : "Knowledge"}</DialogTitle><DialogDescription>Drafts are private to your team. The reply assistant may cite a fact only after it is published.</DialogDescription></DialogHeader>{target ? <KnowledgeForm key={formKey(target)} target={target} onDone={onClose} /> : null}</DialogContent></Dialog>;
}
function KnowledgeForm({ target, onDone }: { target: FormTarget; onDone: () => void }) {
  const { create, update } = useKnowledgeMutations();
  const form = useForm<KnowledgeFormValues>({ resolver: zodResolver(knowledgeFormSchema), defaultValues: target.mode === "create" ? EMPTY_FORM : formFromItem(target.item) });
  const mutation = target.mode === "edit" ? update : create;
  async function submit(values: KnowledgeFormValues) {
    const input = toInput(values);
    try {
      if (target.mode === "edit") await update.mutateAsync({ itemId: target.item.id, body: input });
      else await create.mutateAsync(target.mode === "version" ? { ...input, supersedes_id: target.item.id } : input);
      toast.success(target.mode === "edit" ? "Draft saved" : "Draft created"); onDone();
    } catch (error) { form.setError("root.server", { message: error instanceof Error ? error.message : "Could not save this knowledge entry." }); }
  }
  return <Form {...form}><form className="grid gap-5" onSubmit={(event) => { void form.handleSubmit(submit)(event); }} noValidate><KnowledgeFormFields />{form.formState.errors.root?.server ? <p role="alert" className="text-sm text-destructive">{form.formState.errors.root.server.message}</p> : null}<DialogFooter><Button type="button" variant="outline" onClick={onDone} disabled={mutation.isPending}>Cancel</Button><Button type="submit" disabled={mutation.isPending}>{mutation.isPending ? "Saving…" : target.mode === "edit" ? "Save draft" : "Save as draft"}</Button></DialogFooter></form></Form>;
}
function dialogTitle(target: FormTarget): string { if (target.mode === "create") return "New knowledge"; if (target.mode === "edit") return `Edit draft v${target.item.version}`; return `New version of “${target.item.title}” (v${target.item.version + 1})`; }
function formKey(target: FormTarget): string { return target.mode === "create" ? "create" : `${target.mode}:${target.item.id}`; }
