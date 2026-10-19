import { useState, type SubmitEvent } from "react";
import { Sparkles } from "lucide-react";
import { Link } from "react-router";
import { useAccountPath } from "@/features/session/workspace";
import { ApiError } from "@/shared/api/client";
import { Button } from "@/shared/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/shared/ui/card";
import { Checkbox } from "@/shared/ui/checkbox";
import { Label } from "@/shared/ui/label";
import { Textarea } from "@/shared/ui/textarea";
import { useGenerateWorkflow } from "./api";
import { LIMITS, MESSAGE_CHANNELS, toDraftDefinition, type MessageChannel } from "./definition";
import { channelLabels } from "./describe";
import type { StartingPoint } from "./NewAutomation";

export function GeneratePanel({ connected, onGenerated }: { connected: MessageChannel[]; onGenerated: (start: StartingPoint) => void }) {
  const generate = useGenerateWorkflow();
  const path = useAccountPath();
  const [goal, setGoal] = useState("");
  const [excluded, setExcluded] = useState<MessageChannel[]>([]);
  const [problem, setProblem] = useState<string>();
  const channels = connected.filter((channel) => !excluded.includes(channel));
  const unavailable = generate.error instanceof ApiError && generate.error.status === 503;
  function submit(event: SubmitEvent) {
    event.preventDefault(); const trimmed = goal.trim();
    if (!trimmed) { setProblem("Describe what the message rule should do."); return; }
    if (!channels.length) { setProblem("Choose at least one channel."); return; }
    setProblem(undefined);
    generate.mutate({ goal: trimmed, channels }, { onSuccess: (result) => { onGenerated({ draft: { name: result.name, description: result.description, definition: toDraftDefinition(result.definition) }, limitations: result.limitations }); } });
  }
  return <Card><CardHeader><CardTitle>Describe what you want</CardTitle><CardDescription>Get an editable draft to review, test, and save. Nothing runs until you publish it.</CardDescription></CardHeader><CardContent><form className="grid gap-4" onSubmit={submit} noValidate>
    <div className="grid gap-2"><Label htmlFor="rule-goal">What should this message rule do?</Label><Textarea id="rule-goal" value={goal} maxLength={LIMITS.goal} rows={3} placeholder="When someone asks about pricing, create a lead and assign it to Sam. Escalate anything mentioning a complaint." onChange={(event) => { setGoal(event.target.value); }} /><p className="text-xs text-muted-foreground">{goal.length} / {LIMITS.goal} characters</p>{problem ? <p role="alert" className="text-sm text-destructive">{problem}</p> : null}</div>
    {connected.length ? <fieldset className="grid gap-2"><legend className="text-sm font-medium">Run on</legend><div className="flex flex-wrap gap-3">{MESSAGE_CHANNELS.filter((channel) => connected.includes(channel)).map((channel) => <label key={channel} className="flex items-center gap-2 rounded-md border border-border px-3 py-2 text-sm"><Checkbox checked={!excluded.includes(channel)} onCheckedChange={() => { setExcluded((current) => current.includes(channel) ? current.filter((item) => item !== channel) : [...current, channel]); }} />{channelLabels[channel]}</label>)}</div></fieldset> : <p className="text-sm text-muted-foreground">Description drafting needs a connected channel. <Link className="text-primary underline" to={path("channels")}>Connect a channel</Link>, or build the rule yourself below.</p>}
    {unavailable ? <p role="alert" className="text-sm text-destructive">Description drafting is unavailable because this Inquiry server has no AI provider configured. Build the rule yourself below.</p> : null}
    {generate.isError && !unavailable ? <p role="alert" className="text-sm text-destructive">{generate.error instanceof Error ? generate.error.message : "Could not draft this message rule."}</p> : null}
    <Button type="submit" className="w-fit" disabled={!connected.length || generate.isPending}><Sparkles size={16} aria-hidden />{generate.isPending ? "Drafting…" : "Draft message rule"}</Button>
    <p className="text-xs text-muted-foreground">Your description and active teammates’ names go to your configured AI provider so it can choose assignees. Conversations, customer details, emails, and internal IDs are not sent.</p>
  </form></CardContent></Card>;
}
