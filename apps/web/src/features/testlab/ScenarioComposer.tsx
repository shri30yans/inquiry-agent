import { Play } from "lucide-react";
import { cn } from "@/shared/lib/cn";
import { Button } from "@/shared/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/shared/ui/card";
import { Input } from "@/shared/ui/input";
import { Label } from "@/shared/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/shared/ui/select";
import { Textarea } from "@/shared/ui/textarea";
import type { Agent } from "@/features/agents/api";
import type { TestScenario, TestVersion } from "./api";
import { EarlierMessages } from "./EarlierMessages";
import { SCENARIO_PRESETS } from "./scenarios";

interface ComposerProps {
  agents: Agent[];
  agentId: string;
  onAgentChange: (agentId: string) => void;
  scenario: TestScenario;
  onScenarioChange: (scenario: TestScenario) => void;
  presetId: string | undefined;
  onPreset: (presetId: string) => void;
  running: boolean;
  onRun: () => void;
}

const VERSIONS: ReadonlyArray<{ value: TestVersion; label: string }> = [
  { value: "draft", label: "Saved draft" },
  { value: "live", label: "Live version" },
];

/** Everything needed to set up one test: which agent, which version, and the customer's email. */
export function ScenarioComposer({ agents, agentId, onAgentChange, scenario, onScenarioChange, presetId, onPreset, running, onRun }: ComposerProps) {
  const agent = agents.find((item) => item.id === agentId);
  const set = <K extends keyof TestScenario>(key: K, value: TestScenario[K]) => { onScenarioChange({ ...scenario, [key]: value }); };
  const preset = SCENARIO_PRESETS.find((item) => item.id === presetId);
  const liveAvailable = (agent?.active_version ?? 0) > 0;
  return (
    <Card className="lg:sticky lg:top-4">
      <CardHeader><CardTitle className="text-base">Customer email</CardTitle><CardDescription>Nothing here is saved or sent to anyone.</CardDescription></CardHeader>
      <CardContent>
        <form className="grid gap-5" onSubmit={(event) => { event.preventDefault(); onRun(); }}>
          <div className="grid gap-1.5">
            <Label htmlFor="lab-agent">Agent</Label>
            <Select value={agentId} onValueChange={onAgentChange}>
              <SelectTrigger id="lab-agent"><SelectValue placeholder="Choose an agent" /></SelectTrigger>
              <SelectContent>{agents.map((item) => <SelectItem key={item.id} value={item.id}>{item.name}</SelectItem>)}</SelectContent>
            </Select>
          </div>
          <div className="grid gap-1.5">
            <span id="lab-version-label" className="text-sm font-medium">Version to test</span>
            <div role="radiogroup" aria-labelledby="lab-version-label" className="grid grid-cols-2 gap-1 rounded-md bg-muted p-1">
              {VERSIONS.map(({ value, label }) => {
                const unavailable = value === "live" && !liveAvailable;
                return (
                  <button key={value} type="button" role="radio" aria-checked={scenario.version === value} disabled={unavailable}
                    onClick={() => { set("version", value); }}
                    className={cn("rounded-sm px-3 py-1.5 text-sm font-medium transition-colors focus-visible:outline-none focus-visible:ring-[3px] focus-visible:ring-ring disabled:cursor-not-allowed disabled:text-muted-foreground/60", scenario.version === value ? "bg-card text-foreground shadow-card" : "text-muted-foreground hover:text-foreground")}>
                    {label}{value === "live" && liveAvailable ? ` (v${agent?.active_version})` : ""}
                  </button>
                );
              })}
            </div>
            <p className="text-xs text-muted-foreground">{scenario.version === "draft" ? "Uses the instructions as last saved, before publishing." : "Uses exactly what customers get today."}</p>
          </div>
          <div className="grid gap-2">
            <span className="text-sm font-medium">Start from</span>
            <div className="flex flex-wrap gap-2" role="group" aria-label="Example scenarios">
              {SCENARIO_PRESETS.map((item) => <Button key={item.id} type="button" size="sm" variant={item.id === presetId ? "secondary" : "outline"} aria-pressed={item.id === presetId} onClick={() => { onPreset(item.id); }}>{item.label}</Button>)}
            </div>
            {preset ? <p className="text-xs text-muted-foreground">{preset.hint}</p> : null}
          </div>
          <div className="grid grid-cols-2 gap-3">
            <div className="grid gap-1.5">
              <Label htmlFor="lab-channel">Channel</Label>
              <Select value={scenario.channel} onValueChange={(value) => { set("channel", value as TestScenario["channel"]); }}>
                <SelectTrigger id="lab-channel"><SelectValue /></SelectTrigger>
                <SelectContent><SelectItem value="email">Email</SelectItem><SelectItem value="website">Website</SelectItem><SelectItem value="whatsapp">WhatsApp</SelectItem></SelectContent>
              </Select>
            </div>
            <div className="grid gap-1.5"><Label htmlFor="lab-subject">Subject</Label><Input id="lab-subject" value={scenario.subject} onChange={(event) => { set("subject", event.target.value); }} disabled={scenario.channel !== "email"} /></div>
          </div>
          <EarlierMessages turns={scenario.earlier} onChange={(turns) => { set("earlier", turns); }} disabled={running} />
          <div className="grid gap-1.5">
            <Label htmlFor="lab-message">Customer message</Label>
            <Textarea id="lab-message" rows={5} maxLength={4000} value={scenario.message} onChange={(event) => { set("message", event.target.value); }}
              onKeyDown={(event) => { if (event.key === "Enter" && (event.metaKey || event.ctrlKey)) { event.preventDefault(); onRun(); } }} />
            <p className="text-xs text-muted-foreground">Press Ctrl or ⌘ + Enter to run.</p>
          </div>
          <Button type="submit" disabled={running || !scenario.message.trim() || !agentId} aria-busy={running} className="w-full"><Play size={14} aria-hidden />{running ? "Running…" : "Run test"}</Button>
        </form>
      </CardContent>
    </Card>
  );
}
