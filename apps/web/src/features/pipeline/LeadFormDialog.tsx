import { useEffect, type SyntheticEvent } from "react";
import { useForm, useWatch } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "zod";
import { Button } from "@/shared/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/shared/ui/dialog";
import { Form, FormControl, FormField, FormItem, FormLabel, FormMessage } from "@/shared/ui/form";
import { Input } from "@/shared/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/shared/ui/select";
import { Textarea } from "@/shared/ui/textarea";
import { useMembers, memberName } from "@/features/members/api";
import { useCreateLead, useUpdateLead, type Lead } from "./api";
import { parseMajorInput, toMajorInput } from "./money";
import { STAGES } from "./stages";

const schema = z.object({
  title: z.string().trim().min(1, "Enter a lead name.").max(200),
  contact_name: z.string().max(200), contact_email: z.string().max(320), company: z.string().max(200),
  value: z.string(), currency: z.string().regex(/^[A-Z]{3}$/, "Use a three-letter currency code."),
  stage: z.enum(["new", "qualified", "proposal", "negotiation", "won", "lost"]),
  owner_user_id: z.string(), next_step: z.string().max(1000), follow_up: z.string(), loss_reason: z.string().max(1000),
}).superRefine((value, context) => {
  if (parseMajorInput(value.value, value.currency) === undefined) context.addIssue({ code: "custom", path: ["value"], message: "Enter a valid non-negative value for this currency." });
  if (value.stage === "lost" && !value.loss_reason.trim()) context.addIssue({ code: "custom", path: ["loss_reason"], message: "Add a reason when marking a lead lost." });
});

type Values = z.infer<typeof schema>;

export function LeadFormDialog({ openLead, lead, onClose }: { openLead: string; lead?: Lead; onClose: () => void }) {
  const isNew = openLead === "new";
  const members = useMembers();
  const create = useCreateLead();
  const update = useUpdateLead();
  const form = useForm<Values>({ resolver: zodResolver(schema), defaultValues: valuesFromLead(lead) });
  const stage = useWatch({ control: form.control, name: "stage" });
  const pending = create.isPending || update.isPending;
  useEffect(() => { form.reset(valuesFromLead(lead)); }, [form, lead]);

  async function submit(values: Values) {
    const minor = parseMajorInput(values.value, values.currency);
    if (minor === undefined) return;
    const followUp = values.follow_up ? new Date(`${values.follow_up}T12:00:00`).toISOString() : null;
    if (lead) {
      await update.mutateAsync({ lead, update: {
        title: values.title.trim(), contact_name: values.contact_name.trim(), contact_email: values.contact_email.trim(), company: values.company.trim(),
        ...(minor === null ? { clear_value: true } : { value_minor: minor }), currency: values.currency, stage: values.stage,
        owner_user_id: values.owner_user_id, next_step: values.next_step.trim(), ...(followUp ? { follow_up_at: followUp } : { clear_follow_up: true }),
        loss_reason: values.loss_reason.trim(), expected_updated_at: lead.updated_at,
      } });
    } else {
      await create.mutateAsync({ title: values.title.trim(), contact_name: values.contact_name.trim(), contact_email: values.contact_email.trim(), company: values.company.trim(), value_minor: minor, currency: values.currency, owner_user_id: values.owner_user_id, conversation_id: "", stage: values.stage, next_step: values.next_step.trim(), follow_up_at: followUp, loss_reason: values.loss_reason.trim() });
    }
    onClose();
  }

  function handleSubmit(event: SyntheticEvent<HTMLFormElement>) {
    event.preventDefault();
    void form.handleSubmit((values) => submit(values).catch((error: unknown) => { form.setError("root", { message: error instanceof Error ? error.message : "Could not save this lead." }); }))(event);
  }

  return <Dialog open={Boolean(openLead)} onOpenChange={(open) => { if (!open) onClose(); }}><DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-xl"><DialogHeader><DialogTitle>{isNew ? "New lead" : "Edit lead"}</DialogTitle><DialogDescription>Keep opportunity details and next steps current.</DialogDescription></DialogHeader>
    <Form {...form}><form className="grid gap-4" onSubmit={handleSubmit}>
      <Field name="title" label="Lead name" control={form.control} /><div className="grid gap-4 sm:grid-cols-2"><Field name="contact_name" label="Contact name" control={form.control} /><Field name="contact_email" label="Contact email" control={form.control} /><Field name="company" label="Company" control={form.control} /><Field name="currency" label="Currency code" control={form.control} /></div>
      <div className="grid gap-4 sm:grid-cols-2"><Field name="value" label="Value" control={form.control} /><SelectField name="stage" label="Stage" control={form.control} options={STAGES.map((stage) => ({ value: stage.id, label: stage.label }))} /><SelectField name="owner_user_id" label="Owner" control={form.control} options={[{ value: "unassigned", label: "Unassigned" }, ...(members.data ?? []).map((member) => ({ value: member.id, label: memberName(member) }))]} /><Field name="follow_up" label="Follow-up date" control={form.control} type="date" /></div>
      <Field name="next_step" label="Next step" control={form.control} textarea />
      {stage === "lost" && <Field name="loss_reason" label="Reason lost" control={form.control} textarea />}
      {(create.isError || update.isError || form.formState.errors.root) && <p className="text-sm text-destructive" role="alert">{form.formState.errors.root?.message ?? (create.error instanceof Error ? create.error.message : update.error instanceof Error ? update.error.message : "Could not save this lead.")}</p>}
      <DialogFooter><Button type="button" variant="outline" onClick={onClose}>Cancel</Button><Button type="submit" disabled={pending}>{pending ? "Saving…" : "Save lead"}</Button></DialogFooter>
    </form></Form>
  </DialogContent></Dialog>;
}

function Field({ name, label, control, type = "text", textarea = false }: { name: keyof Values; label: string; control: ReturnType<typeof useForm<Values>>["control"]; type?: string; textarea?: boolean }) {
  return <FormField control={control} name={name} render={({ field }) => <FormItem><FormLabel>{label}</FormLabel><FormControl>{textarea ? <Textarea {...field} /> : <Input {...field} type={type} />}</FormControl><FormMessage /></FormItem>} />;
}

function SelectField({ name, label, control, options }: { name: "stage" | "owner_user_id"; label: string; control: ReturnType<typeof useForm<Values>>["control"]; options: { value: string; label: string }[] }) {
  return <FormField control={control} name={name} render={({ field }) => <FormItem><FormLabel>{label}</FormLabel><Select value={name === "owner_user_id" ? field.value || "unassigned" : field.value} onValueChange={(value) => { field.onChange(name === "owner_user_id" && value === "unassigned" ? "" : value); }}><FormControl><SelectTrigger><SelectValue /></SelectTrigger></FormControl><SelectContent>{options.map((option) => <SelectItem key={option.value} value={option.value}>{option.label}</SelectItem>)}</SelectContent></Select><FormMessage /></FormItem>} />;
}

function valuesFromLead(lead?: Lead): Values {
  return {
    title: lead?.title ?? "", contact_name: lead?.contact_name ?? "", contact_email: lead?.contact_email ?? "", company: lead?.company ?? "",
    value: lead?.value_minor == null ? "" : toMajorInput(lead.value_minor, lead.currency), currency: lead?.currency ?? "USD", stage: lead?.stage ?? "new",
    owner_user_id: lead?.owner_user_id ?? "", next_step: lead?.next_step ?? "", follow_up: lead?.follow_up_at ? lead.follow_up_at.slice(0, 10) : "", loss_reason: lead?.loss_reason ?? "",
  };
}
