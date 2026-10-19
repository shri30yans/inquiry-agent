import { Link, useParams } from "react-router";
import { Bot, Plus } from "lucide-react";
import { canManage } from "@/features/session/api";
import { useWorkspace, useAccountPath } from "@/features/session/workspace";
import { useHandlingPolicies } from "@/features/handling/api";
import { Button } from "@/shared/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/shared/ui/card";
import { EmptyState } from "@/shared/ui/empty-state";
import { ErrorState } from "@/shared/ui/error-state";
import { LoadingState } from "@/shared/ui/loading-state";
import { PageHeader } from "@/shared/ui/page-header";
import { AgentEditor } from "@/features/agents/AgentEditor";
import { useAgents } from "@/features/agents/api";

export function AgentsPage() {
  const { agentId } = useParams();
  const path = useAccountPath();
  const { role } = useWorkspace();
  const agents = useAgents();
  const policies = useHandlingPolicies();
  const manage = canManage(role) && !!agents.data?.can_manage;
  const title = agentId === "new" ? "New AI agent" : "AI agents";
  for (const query of [agents, policies]) {
    if (query.isPending)
      return <div className="grid min-h-0 flex-1 gap-6 overflow-auto p-4 sm:p-6"><PageHeader title={title} /><LoadingState label="Loading AI agents" /></div>;
    if (query.isError)
      return <div className="grid min-h-0 flex-1 gap-6 overflow-auto p-4 sm:p-6"><PageHeader title={title} /><ErrorState error={query.error} onRetry={() => { void query.refetch(); }} /></div>;
  }
  if (!agents.data || !policies.data) return null;
  if (agentId) {
    const agent = agents.data.agents.find((item) => item.id === agentId);
    if (agentId !== "new" && !agent)
      return (
        <div className="grid min-h-0 flex-1 gap-6 overflow-auto p-4 sm:p-6"><PageHeader title="AI agent" actions={<Button asChild variant="outline"><Link to={path("assistant", "agents")}>All agents</Link></Button>} />
          <EmptyState
            title="Agent not found"
            description="Choose an AI agent from this account."
          />
        </div>
      );
    if (agentId === "new" && !manage)
      return (
        <div className="grid min-h-0 flex-1 gap-6 overflow-auto p-4 sm:p-6"><PageHeader title={title} actions={<Button asChild variant="outline"><Link to={path("assistant", "agents")}>All agents</Link></Button>} />
          <EmptyState
            title="Only admins can create agents"
            description="Ask an account owner or admin to configure an AI agent."
          />
        </div>
      );
    const usedBy = policies.data.policies.filter(
      (policy) => policy.agent_id === agentId,
    );
    return (
      <div className="grid min-h-0 flex-1 gap-6 overflow-auto p-4 sm:p-6"><PageHeader title={agent?.name ?? title} description="Define AI identity, guidance, and safety boundaries. Choose this agent in a response policy to use it." actions={<Button asChild variant="outline"><Link to={path("assistant", "agents")}>All agents</Link></Button>} />
        <AgentEditor
          key={agentId}
          agent={agent}
          manage={manage}
          usage={usedBy.length}
        />
        {usedBy.length ? (
          <Card><CardHeader><CardTitle>Used by response policies</CardTitle></CardHeader><CardContent>
            <ul className="grid gap-3">
              {usedBy.map((policy) => (
                <li key={policy.id}>
                  <Link to={path("assistant", "policies", policy.id)}>
                    {policy.name}
                  </Link>
                </li>
              ))}
            </ul>
          </CardContent></Card>
        ) : null}
      </div>
    );
  }
  return (
    <div className="grid min-h-0 flex-1 gap-6 overflow-auto p-4 sm:p-6"><PageHeader title={title} description="Reusable AI guidance and safety boundaries. Response policies decide when an agent runs and whether replies need approval." actions={manage ? <Button asChild><Link to={path("assistant", "agents", "new")}><Plus size={16} aria-hidden />New AI agent</Link></Button> : null} />
      {agents.data.agents.length ? (
        <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
          {agents.data.agents.map((agent) => (
            <Card key={agent.id} className="transition-colors hover:border-primary/50"><Link to={path("assistant", "agents", agent.id)} className="grid content-start gap-4 p-6 text-foreground no-underline focus-visible:outline-none focus-visible:ring-[3px] focus-visible:ring-ring rounded-lg">
              <Bot size={22} className="text-primary" aria-hidden />
              <h2 className="font-semibold">{agent.name}</h2>
              <p className="line-clamp-3 text-sm text-muted-foreground">
                {agent.instructions || "Add guidance for this agent."}
              </p>
              <p className="text-xs text-muted-foreground">
                Used by{" "}
                {
                  policies.data.policies.filter(
                    (policy) => policy.agent_id === agent.id,
                  ).length
                }{" "}
                response policies
              </p>
            </Link></Card>
          ))}
        </div>
      ) : (
        <EmptyState
          icon={<Bot size={22} aria-hidden />}
          title="Give your AI clear instructions"
          description="Create an agent only if you want AI assistance. Human response policies work without one."
          action={
            manage ? (
              <Button asChild><Link to={path("assistant", "agents", "new")}>
                Create AI agent
              </Link></Button>
            ) : undefined
          }
        />
      )}
    </div>
  );
}
