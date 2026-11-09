import { useForm, useWatch } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { memberName, useMembers } from "@/features/members/api";
import { Button } from "@/shared/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/shared/ui/dialog";
import { Form, FormControl, FormDescription, FormField, FormItem, FormLabel, FormMessage } from "@/shared/ui/form";
import { Input } from "@/shared/ui/input";
import { useCreateEscalationRule } from "./api";
import { emptyRuleDraft, RULE_LIMITS, ruleDraftSchema, slaSummary, validateRule, type RuleDraft } from "./ruleForm";
import { toast } from "sonner";

export function EscalationRuleDialog({ open, onClose }: { open: boolean; onClose: () => void }) {
  const create = useCreateEscalationRule();
  const members = useMembers();
  const form = useForm<RuleDraft>({ resolver: zodResolver(ruleDraftSchema), defaultValues: emptyRuleDraft });
  const sla = useWatch({ control: form.control, name: "slaMinutes" });
  const minutes = Number(sla);
  const slaHint = Number.isInteger(minutes) && minutes > 0 ? `${slaSummary(minutes)}. If unresolved, the owner gets an in-app notification.` : "0 means no SLA. Up to 10080 (7 days).";
  function close() { form.reset(emptyRuleDraft); create.reset(); onClose(); }
  async function submit(draft: RuleDraft) {
    const result = validateRule(draft);
    if (!result.ok) return;
    try { await create.mutateAsync(result.rule); toast.success(`Added rule “${result.rule.name}”`); close(); }
    catch (error) { form.setError("root.server", { message: error instanceof Error ? error.message : "Could not create this rule." }); }
  }
  return <Dialog open={open} onOpenChange={(next) => { if (!next && !create.isPending) close(); }}><DialogContent className="max-h-[90vh] overflow-y-auto"><DialogHeader><DialogTitle>New escalation rule</DialogTitle><DialogDescription>Create a reusable phrase rule, then enable it in a response policy. Matching messages move to Needs attention.</DialogDescription></DialogHeader>
    <Form {...form}><form className="grid gap-4" onSubmit={(event) => { void form.handleSubmit(submit)(event); }}>
      <FormField control={form.control} name="name" render={({ field }) => <FormItem><FormLabel>Rule name</FormLabel><FormControl><Input {...field} maxLength={RULE_LIMITS.name} placeholder="Urgent requests" /></FormControl><FormMessage /></FormItem>} />
      <FormField control={form.control} name="matchText" render={({ field }) => <FormItem><FormLabel>Message contains</FormLabel><FormControl><Input {...field} maxLength={RULE_LIMITS.matchText} placeholder="urgent" /></FormControl><FormDescription>Case-insensitive; searches subject and body text on supported channels.</FormDescription><FormMessage /></FormItem>} />
      <FormField control={form.control} name="assigneeUserId" render={({ field }) => <FormItem><FormLabel>Assign to</FormLabel><FormControl><select {...field} disabled={members.isPending} className="h-10 rounded-md border border-input bg-background px-3 text-sm focus-visible:outline-none focus-visible:ring-[3px] focus-visible:ring-ring"><option value="">Keep current assignee</option>{members.data?.map((member) => <option key={member.id} value={member.id}>{memberName(member)}</option>)}</select></FormControl>{members.isError ? <FormDescription className="text-destructive">Could not load teammates. Refresh and try again.</FormDescription> : <FormDescription>Leave empty to keep the current owner.</FormDescription>}<FormMessage /></FormItem>} />
      <div className="grid gap-4 sm:grid-cols-2"><FormField control={form.control} name="priority" render={({ field }) => <FormItem><FormLabel>Priority</FormLabel><FormControl><Input {...field} type="number" min={0} max={RULE_LIMITS.priorityMax} /></FormControl><FormDescription>0 to 1000. Highest priority match wins.</FormDescription><FormMessage /></FormItem>} /><FormField control={form.control} name="slaMinutes" render={({ field }) => <FormItem><FormLabel>SLA in minutes</FormLabel><FormControl><Input {...field} type="number" min={0} max={RULE_LIMITS.slaMinutesMax} /></FormControl><FormDescription>{slaHint}</FormDescription><FormMessage /></FormItem>} /></div>
      {form.formState.errors.root?.server ? <p role="alert" className="text-sm text-destructive">{form.formState.errors.root.server.message}</p> : null}
      <DialogFooter><Button type="button" variant="outline" onClick={close} disabled={create.isPending}>Cancel</Button><Button type="submit" disabled={create.isPending}>{create.isPending ? "Adding…" : "Add rule"}</Button></DialogFooter>
    </form></Form>
  </DialogContent></Dialog>;
}
