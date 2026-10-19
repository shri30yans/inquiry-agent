import { useState } from "react";
import { Link, useNavigate } from "react-router";
import { zodResolver } from "@hookform/resolvers/zod";
import { useForm, useWatch } from "react-hook-form";
import { toast } from "sonner";
import { useAccountPath } from "@/features/session/workspace";
import type { Channel } from "@/shared/api/channelTypes";
import type { EscalationRule } from "@/features/escalations/api";
import type { Agent } from "@/features/agents/api";
import { CreateAgentDialog } from "@/features/agents/CreateAgentDialog";
import { Button } from "@/shared/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/shared/ui/card";
import { Checkbox } from "@/shared/ui/checkbox";
import { Form, FormControl, FormDescription, FormField, FormItem, FormLabel, FormMessage } from "@/shared/ui/form";
import { Input } from "@/shared/ui/input";
import { Textarea } from "@/shared/ui/textarea";
import { KnownAnswersEditor } from "@/features/handling/KnownAnswersEditor";
import { useSaveHandlingPolicy, type HandlingPolicy, type HandlingPolicyInput } from "@/features/handling/api";
import { policyFormSchema } from "@/features/handling/policyForm";

const DEFAULT_HANDOFF = "I’m checking with our team and will get back to you.";
const defaults = (policy?: HandlingPolicy): HandlingPolicyInput => policy ? { name: policy.name, response_mode: policy.response_mode, handoff_message: policy.handoff_message, agent_id: policy.agent_id, known_answers: policy.known_answers, escalation_rule_ids: policy.escalation_rule_ids } : { name: "", response_mode: "human", handoff_message: DEFAULT_HANDOFF, agent_id: null, known_answers: [], escalation_rule_ids: [] };

export function ResponsePolicyEditor({ policy, agents, channels, escalations, configured, manage }: { policy: HandlingPolicy | undefined; agents: Agent[]; escalations: EscalationRule[]; channels: Channel[]; configured: boolean; manage: boolean }) {
  const path = useAccountPath();
  const navigate = useNavigate();
  const save = useSaveHandlingPolicy();
  const [creatingAgent, setCreatingAgent] = useState(false);
  const [savedRevision, setSavedRevision] = useState(policy?.revision);
  const form = useForm<HandlingPolicyInput>({ resolver: zodResolver(policyFormSchema), defaultValues: defaults(policy) });
  const mode = useWatch({ control: form.control, name: "response_mode" });
  const answers = useWatch({ control: form.control, name: "known_answers" });
  const selectedRules = useWatch({ control: form.control, name: "escalation_rule_ids" });
  const agentId = useWatch({ control: form.control, name: "agent_id" });
  const useAI = mode !== "human" && agentId !== null;
  const usedBy = channels.filter((channel) => channel.handling_policy_id === policy?.id);

  async function submit(input: HandlingPolicyInput) {
    try {
      const saved = await save.mutateAsync({ ...(policy ? { policyId: policy.id, expectedRevision: savedRevision ?? policy.revision } : {}), input: { ...input, name: input.name.trim(), agent_id: useAI ? input.agent_id : null, known_answers: input.known_answers.map((answer) => ({ ...answer, phrases: answer.phrases.map((phrase) => phrase.trim()).filter(Boolean) })) } });
      if (policy) setSavedRevision(saved.revision);
      toast.success("Response policy saved");
      if (!policy) void navigate(path("assistant", "policies", saved.id));
    } catch (error) { form.setError("root.server", { message: error instanceof Error ? error.message : "Could not save this policy." }); }
  }

  return <>
    <CreateAgentDialog open={creatingAgent} onClose={() => { setCreatingAgent(false); }} onCreated={(agent) => { form.setValue("agent_id", agent.id); setCreatingAgent(false); }} />
    <div className="grid items-start gap-5 xl:grid-cols-[minmax(0,2fr)_minmax(16rem,1fr)]">
      <Card><CardHeader><CardTitle>Response behavior</CardTitle><CardDescription>Check fixed answers first, then optionally use one AI agent.</CardDescription></CardHeader><CardContent>
        <Form {...form}><form className="grid gap-5" onSubmit={(event) => { void form.handleSubmit(submit)(event); }}>
          <FormField control={form.control} name="name" render={({ field }) => <FormItem><FormLabel>Policy name</FormLabel><FormControl><Input {...field} maxLength={120} placeholder="e.g. Support with approval" /></FormControl><FormMessage /></FormItem>} />
          <FormField control={form.control} name="response_mode" render={({ field }) => <FormItem><FormLabel>Reply approval</FormLabel><FormControl><select {...field} disabled={policy?.is_system_default} className="h-10 w-full rounded-md border border-input bg-background px-3 text-sm focus-visible:outline-none focus-visible:ring-[3px] focus-visible:ring-ring"><option value="human">Human replies only</option><option value="draft_only">Approve every reply</option><option value="safe_auto">Send eligible replies automatically</option></select></FormControl><FormDescription>{mode === "human" ? "Your team writes and sends replies. Fixed answers and AI are off." : mode === "draft_only" ? "Fixed answers and AI suggestions are saved as drafts for teammate approval." : "Fixed answers and eligible AI replies can send after channel delivery checks. Unmatched or unsafe messages stay with your team."}</FormDescription><FormMessage /></FormItem>} />
          {policy?.is_system_default ? <p className="text-sm text-muted-foreground">This is the safe default for new channels. Create another policy to enable replies.</p> : null}
          {mode !== "human" ? <KnownAnswersEditor value={answers} onChange={(value) => { form.setValue("known_answers", value, { shouldDirty: true }); }} /> : null}
          {mode !== "human" ? <label className="flex items-start gap-3"><Checkbox aria-label="Use AI for messages without a known answer" checked={useAI} onCheckedChange={(checked) => { form.setValue("agent_id", checked ? (agentId || "") : null, { shouldDirty: true }); }} /><span className="grid gap-1 text-sm font-medium">Use AI for messages without a known answer<span className="font-normal text-muted-foreground">Optional. Without AI, unmatched messages remain in the human inbox.</span></span></label> : null}
          {mode !== "human" && useAI ? <div className="grid gap-3"><label className="grid gap-2 text-sm font-medium" htmlFor="policy-agent">AI agent<select id="policy-agent" value={agentId || ""} onChange={(event) => { form.setValue("agent_id", event.target.value || null, { shouldDirty: true }); }} className="h-10 rounded-md border border-input bg-background px-3 text-sm focus-visible:outline-none focus-visible:ring-[3px] focus-visible:ring-ring"><option value="">Choose an AI agent</option>{agents.map((agent) => <option key={agent.id} value={agent.id}>{agent.name}</option>)}</select><span className="text-muted-foreground">One agent provides guidance for this policy.</span></label><Button type="button" variant="outline" onClick={() => { setCreatingAgent(true); }}>Create an AI agent</Button><FormField control={form.control} name="handoff_message" render={({ field }) => <FormItem><FormLabel>Handoff message</FormLabel><FormControl><Textarea {...field} maxLength={500} rows={3} /></FormControl><FormDescription>Approved wording for handing a request to your team. Alerts and response deadlines are configured by escalation rules.</FormDescription><FormMessage /></FormItem>} /></div> : null}
          <section className="grid gap-3 border-t border-border pt-5" aria-label="Escalation selection"><h3 className="font-semibold">When to bring in a person</h3><p className="text-sm text-muted-foreground">Selected rules match before fixed answers and AI, then assign an owner and response deadline.</p>{escalations.length ? escalations.map((rule) => <label key={rule.id} className="flex items-start gap-3"><Checkbox checked={selectedRules.includes(rule.id)} onCheckedChange={(checked) => { form.setValue("escalation_rule_ids", checked ? [...selectedRules, rule.id] : selectedRules.filter((id) => id !== rule.id), { shouldDirty: true }); }} /><span className="grid gap-1 text-sm font-medium">{rule.name}<span className="font-normal text-muted-foreground">Contains “{rule.match_text}” · {rule.sla_minutes ? `${rule.sla_minutes} minute deadline` : "No deadline"}</span></span></label>) : <p className="text-sm text-muted-foreground">No escalation rules yet. Add phrases and owners to bring the right teammate in.</p>}<Link className="text-sm text-primary underline-offset-4 hover:underline" to={path("assistant", "escalations")}>Manage escalation rules</Link></section>
          {useAI && !configured ? <p role="alert" className="text-sm text-destructive">AI replies are unavailable. An administrator needs to configure the AI provider before enabling this mode.</p> : null}
          {form.formState.errors.root?.server ? <p role="alert" className="text-sm text-destructive">{form.formState.errors.root.server.message}</p> : null}
          {!manage ? <p className="text-sm text-muted-foreground">Only account owners and admins can edit policies.</p> : null}
          <Button type="submit" disabled={!manage || save.isPending || (useAI && (!configured || !agentId)) || (mode !== "human" && !useAI && answers.length === 0)}>{save.isPending ? "Saving…" : "Save policy"}</Button>
        </form></Form>
      </CardContent></Card>
      <aside className="grid gap-4"><Card><CardHeader><CardTitle>Used by channels</CardTitle></CardHeader><CardContent className="grid gap-3 text-sm">{usedBy.length ? usedBy.map((channel) => <Link key={channel.id} to={path("channels", channel.id, "handling")}>{channel.name}</Link>) : <p className="text-muted-foreground">After saving, select this policy in a channel’s handling settings.</p>}<Link to={path("channels")}>Manage channels</Link></CardContent></Card><Card><CardHeader><CardTitle>Shared behavior</CardTitle></CardHeader><CardContent className="grid gap-3 text-sm"><p className="text-muted-foreground">Channels sharing this policy share its fixed answers, approval mode, agent, and selected escalation rules.</p>{usedBy.length ? <p className="text-muted-foreground">Saving updates behavior for {usedBy.length} {usedBy.length === 1 ? "channel" : "channels"}.</p> : null}</CardContent></Card></aside>
    </div>
  </>;
}
