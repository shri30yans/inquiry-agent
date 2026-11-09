import { useState, type SubmitEvent } from "react";
import { FlaskConical } from "lucide-react";
import { Button } from "@/shared/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/shared/ui/card";
import { Input } from "@/shared/ui/input";
import { Label } from "@/shared/ui/label";
import { Textarea } from "@/shared/ui/textarea";
import { useSimulateWorkflow, type Evaluation } from "./api";
import { MESSAGE_CHANNELS, type DraftDefinition, type MessageChannel } from "./definition";
import { channelLabels, type NameOf } from "./describe";
import { SimulationResult } from "./SimulationResult";

interface Outcome { evaluation: Evaluation; channel: MessageChannel; tested: string }
export function SimulationPanel({ workflowId, definition, nameOf }: { workflowId: string; definition: DraftDefinition; nameOf: NameOf }) {
  const simulate = useSimulateWorkflow(workflowId);
  const [channel, setChannel] = useState<MessageChannel>(definition.trigger.channels[0] ?? "email");
  const [subject, setSubject] = useState("");
  const [body, setBody] = useState("");
  const [outcome, setOutcome] = useState<Outcome>();
  const current = JSON.stringify(definition);
  function submit(event: SubmitEvent) { event.preventDefault(); simulate.mutate({ definition, input: { channel, subject: channel === "email" ? subject : "", body } }, { onSuccess: (evaluation) => { setOutcome({ evaluation, channel, tested: current }); } }); }
  return <Card><CardHeader><CardTitle>Test with a sample message</CardTitle><CardDescription>See what this rule would do with a message, including unsaved changes. Testing changes nothing.</CardDescription></CardHeader><CardContent className="grid gap-4"><form className="grid gap-4" onSubmit={submit}><div className="grid gap-4 sm:grid-cols-2"><div className="grid gap-2"><Label htmlFor="simulation-channel">Channel</Label><select id="simulation-channel" value={channel} onChange={(event) => { setChannel(event.target.value as MessageChannel); }} className="h-10 rounded-md border border-input bg-background px-3 text-sm focus-visible:outline-none focus-visible:ring-[3px] focus-visible:ring-ring">{MESSAGE_CHANNELS.map((option) => <option key={option} value={option}>{channelLabels[option]}</option>)}</select></div>{channel === "email" ? <div className="grid gap-2"><Label htmlFor="simulation-subject">Subject</Label><Input id="simulation-subject" value={subject} onChange={(event) => { setSubject(event.target.value); }} placeholder="Question about my invoice" /></div> : null}</div><div className="grid gap-2"><Label htmlFor="simulation-body">Message</Label><Textarea id="simulation-body" rows={3} value={body} onChange={(event) => { setBody(event.target.value); }} placeholder="Hi, I was charged twice this month and need a refund." /></div><Button type="submit" className="w-fit" disabled={simulate.isPending}><FlaskConical size={16} aria-hidden />{simulate.isPending ? "Testing…" : "Run test"}</Button></form>
    <div aria-live="polite">{simulate.isError ? <p role="alert" className="text-sm text-destructive">{simulate.error instanceof Error ? simulate.error.message : "Could not run this simulation."}</p> : null}{outcome && !simulate.isError ? <SimulationResult evaluation={outcome.evaluation} channel={outcome.channel} channelMatched={definition.trigger.channels.includes(outcome.channel)} stale={outcome.tested !== current} nameOf={nameOf} /> : null}</div>
  </CardContent></Card>;
}
