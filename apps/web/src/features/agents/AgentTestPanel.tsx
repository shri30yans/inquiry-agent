import { useRef, useState } from "react";
import { Button } from "@/shared/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/shared/ui/card";
import { Label } from "@/shared/ui/label";
import { Textarea } from "@/shared/ui/textarea";
import { useTestAgent, type AgentTestResult } from "./api";

export function AgentTestPanel({ agentId, agentRevision, disabled = false }: { agentId?: string; agentRevision?: number; disabled?: boolean }) {
  const test = useTestAgent();
  const [message, setMessage] = useState("");
  const [channel, setChannel] = useState("website");
  const [failure, setFailure] = useState<string>();
  const [result, setResult] = useState<AgentTestResult>();
  const [testedInput, setTestedInput] = useState<{ message: string; channel: string; revision?: number }>();
  const inputRevision = useRef(0);

  function clearResult() {
    inputRevision.current += 1;
    setResult(undefined);
    setTestedInput(undefined);
    setFailure(undefined);
    test.reset();
  }

  async function runTest() {
    if (!agentId || disabled || !message.trim()) return;
    const revision = inputRevision.current;
    const sample = message.trim();
    setFailure(undefined);
    try {
      const response = await test.mutateAsync({ agentId, message: sample, channel });
      if (revision === inputRevision.current) { setResult(response); setTestedInput({ message: sample, channel, revision: agentRevision }); }
    } catch (error) {
      if (revision === inputRevision.current) setFailure(error instanceof Error ? error.message : "The test could not run.");
    }
  }

  return <Card><CardHeader><CardTitle>Test this agent</CardTitle><CardDescription>Try a customer message. The test does not create a conversation or message.</CardDescription></CardHeader><CardContent className="grid gap-4">
    <div className="grid gap-2"><Label htmlFor="agent-test-channel">Channel</Label><select id="agent-test-channel" className="h-10 rounded-md border border-input bg-background px-3 text-sm focus-visible:outline-none focus-visible:ring-[3px] focus-visible:ring-ring" value={channel} onChange={(event) => { clearResult(); setChannel(event.target.value); }}><option value="website">Website</option><option value="email">Email</option><option value="whatsapp">WhatsApp</option></select></div>
    <div className="grid gap-2"><Label htmlFor="agent-test-message">Sample customer message</Label><Textarea id="agent-test-message" value={message} maxLength={4000} rows={5} onChange={(event) => { clearResult(); setMessage(event.target.value); }} /></div>
    <Button variant="secondary" disabled={!agentId || disabled || !message.trim() || test.isPending} onClick={() => { void runTest(); }}>{test.isPending ? "Testing…" : "Run test"}</Button>
    {disabled ? <p className="text-sm text-muted-foreground">Save the draft before testing so the test uses the current guidance and safety rules.</p> : null}
    {failure ? <p role="alert" className="text-sm text-destructive">{failure}</p> : null}
    {result && testedInput && !disabled && testedInput.revision === agentRevision ? <section className="grid gap-3 rounded-lg border border-border p-4" aria-live="polite"><p className="text-xs text-muted-foreground">Tested on {testedInput.channel}: “{testedInput.message}” · draft revision {testedInput.revision}</p><div><p className="text-xs font-medium uppercase text-muted-foreground">Decision</p><p className="font-semibold capitalize">{result.decision.replaceAll("-", " ")}</p></div><div><p className="text-xs font-medium uppercase text-muted-foreground">Reply</p><p className="whitespace-pre-wrap text-sm">{result.reply}</p></div><p className="text-sm text-muted-foreground">{result.reason}</p><div><h3 className="text-sm font-semibold">Cited sources</h3>{result.sources.length ? <ul className="mt-1 list-disc pl-5 text-sm">{result.sources.map((source, index) => <li key={`${source.title}-${index}`}>{source.title} · v{source.version}</li>)}</ul> : <p className="mt-1 text-sm text-muted-foreground">No knowledge entries cited.</p>}</div></section> : null}
  </CardContent></Card>;
}
