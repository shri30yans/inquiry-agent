import { useMemo, useState } from "react";
import { Link, useSearchParams } from "react-router";
import { Bot, FlaskConical } from "lucide-react";
import { Alert, AlertDescription, AlertTitle } from "@/shared/ui/alert";
import { Button } from "@/shared/ui/button";
import { EmptyState } from "@/shared/ui/empty-state";
import { ErrorState } from "@/shared/ui/error-state";
import { LoadingState } from "@/shared/ui/loading-state";
import { PageHeader } from "@/shared/ui/page-header";
import { useAgents, type Agent } from "@/features/agents/api";
import { useHandlingPolicies, type HandlingPolicy } from "@/features/handling/api";
import { canManage } from "@/features/session/api";
import { useAccountPath, useWorkspace } from "@/features/session/workspace";
import { useRunAgentTest, type TestScenario } from "./api";
import { ResultPanel } from "./ResultPanel";
import { RunHistory, type Run } from "./RunHistory";
import { ScenarioComposer } from "./ScenarioComposer";
import { DEFAULT_PRESET, SCENARIO_PRESETS } from "./scenarios";

/**
 * Lets a builder try an agent on a realistic customer email and see exactly
 * what live replies would do: the same prompt, tools, checks and decision.
 */
export function TestLabPage() {
  const { role } = useWorkspace();
  const agents = useAgents();
  const policies = useHandlingPolicies();
  if (!canManage(role)) return <Shell><ErrorState title="Admins only" description="Only account owners and admins can test agents." /></Shell>;
  if (agents.isPending || policies.isPending) return <Shell><LoadingState label="Loading the test lab" /></Shell>;
  if (agents.isError) return <Shell><ErrorState error={agents.error} onRetry={() => void agents.refetch()} /></Shell>;
  if (policies.isError) return <Shell><ErrorState error={policies.error} onRetry={() => void policies.refetch()} /></Shell>;
  if (!agents.data.configured) {
    return <Shell><EmptyState icon={<FlaskConical size={20} aria-hidden />} title="No model is configured" description="Testing runs the real agent, so it needs a model. Set LLM_PROVIDER and its credentials for the API and worker, then reload." /></Shell>;
  }
  if (agents.data.agents.length === 0) {
    return <Shell><EmptyState icon={<Bot size={20} aria-hidden />} title="Create an agent to test" description="Write an agent's instructions first, then come back to see how it answers real emails." action={<NewAgentLink />} /></Shell>;
  }
  const [first] = agents.data.agents;
  if (!first) return null; // the empty list was handled above; this narrows the type
  return <Lab agents={agents.data.agents} fallback={first} policies={policies.data.policies} />;
}

function Shell({ children }: { children: React.ReactNode }) {
  return <main className="mx-auto grid w-full max-w-7xl content-start gap-6 overflow-auto p-6 max-sm:p-4"><PageHeader title="Test lab" />{children}</main>;
}

function NewAgentLink() {
  const path = useAccountPath();
  return <Button asChild><Link to={path("assistant", "agents", "new")}>New agent</Link></Button>;
}

function Lab({ agents, fallback, policies }: { agents: Agent[]; fallback: Agent; policies: HandlingPolicy[] }) {
  const path = useAccountPath();
  const [params, setParams] = useSearchParams();
  const agent = agents.find((item) => item.id === params.get("agent")) ?? fallback;
  const agentId = agent.id;
  const [presetId, setPresetId] = useState<string | undefined>(DEFAULT_PRESET.id);
  const [scenario, setScenario] = useState<TestScenario>({ ...DEFAULT_PRESET.scenario, version: "draft" });
  const [runs, setRuns] = useState<Run[]>([]);
  const [selectedId, setSelectedId] = useState<number>();
  const test = useRunAgentTest();
  const assigned = useMemo(() => policies.filter((policy) => policy.agent_id === agentId), [policies, agentId]);
  const selected = runs.find((run) => run.id === selectedId);

  const run = () => {
    if (!scenario.message.trim()) return;
    const version = scenario.version === "live" && agent.active_version > 0 ? "live" : "draft";
    const sent = { ...scenario, version } satisfies TestScenario;
    test.mutate({ agentId, scenario: sent }, {
      onSuccess: (result) => {
        const id = (runs[0]?.id ?? 0) + 1;
        setRuns((current) => [{ id, agentName: agent.name, scenario: sent, result }, ...current].slice(0, 20));
        setSelectedId(id);
      },
    });
  };

  return (
    <main className="mx-auto grid w-full max-w-7xl content-start gap-6 overflow-auto p-6 max-sm:p-4">
      <PageHeader title="Test lab" description="Try an agent on a real-looking customer email. It runs the same prompt, tools and checks as live replies, but nothing is saved or sent."
        actions={<Button asChild variant="outline"><Link to={path("assistant", "agents", agentId)}>Edit this agent</Link></Button>} />
      <div className="grid items-start gap-6 lg:grid-cols-[minmax(0,24rem)_minmax(0,1fr)]">
        <div className="grid gap-5">
          <ScenarioComposer agents={agents} agentId={agentId} onAgentChange={(id) => { setParams({ agent: id }, { replace: true }); }}
            scenario={scenario} onScenarioChange={(next) => { setScenario(next); setPresetId(undefined); }}
            presetId={presetId} onPreset={(id) => { const preset = SCENARIO_PRESETS.find((item) => item.id === id); if (preset) { setScenario({ ...preset.scenario, version: scenario.version }); setPresetId(id); } }}
            running={test.isPending} onRun={run} />
          <RunHistory runs={runs} selectedId={selectedId} onSelect={setSelectedId} />
        </div>
        <section aria-label="Test result" className="grid min-w-0 gap-5">
          {assigned.length === 0 ? <Alert><AlertTitle>No reply policy uses this agent yet</AlertTitle><AlertDescription>It will not receive customer email until you choose it in a reply policy. Testing still works.</AlertDescription></Alert> : null}
          {test.isError ? <ErrorState title="The test could not run" error={test.error} /> : null}
          {test.isPending ? <LoadingState label="Running the test" rows={4} /> : null}
          {!test.isPending && selected ? <ResultPanel result={selected.result} policySendsAutomatically={assigned.some((policy) => policy.response_mode === "safe_auto")} /> : null}
          {!test.isPending && !selected && !test.isError ? <EmptyState icon={<FlaskConical size={20} aria-hidden />} title="Run a test to see how this agent behaves" description="You will see the reply the customer would get, the knowledge it quotes, every safety check, and what the agent did to get there." /> : null}
        </section>
      </div>
    </main>
  );
}
