import { Link, useParams } from "react-router";
import { Plus, ShieldCheck } from "lucide-react";
import { useWorkspace, useAccountPath } from "@/features/session/workspace";
import { canManage } from "@/features/session/api";
import { useChannels } from "@/features/channels/api";
import { useEscalationRules } from "@/features/escalations/api";
import { useAgents } from "@/features/agents/api";
import { Button } from "@/shared/ui/button";
import { Badge } from "@/shared/ui/badge";
import { Card, CardContent } from "@/shared/ui/card";
import { EmptyState } from "@/shared/ui/empty-state";
import { ErrorState } from "@/shared/ui/error-state";
import { LoadingState } from "@/shared/ui/loading-state";
import { PageHeader } from "@/shared/ui/page-header";
import { useHandlingPolicies } from "@/features/handling/api";
import { responseModeLabels } from "@/features/handling/labels";
import { ResponsePolicyEditor } from "./ResponsePolicyEditor";

export function ResponsePoliciesPage() {
  const { policyId } = useParams();
  const path = useAccountPath();
  const { role } = useWorkspace();
  const policies = useHandlingPolicies();
  const channels = useChannels();
  const agents = useAgents();
  const escalations = useEscalationRules();
  const manage = canManage(role) && !!policies.data?.can_manage;
  const heading = policyId
    ? policyId === "new"
      ? "New response policy"
      : "Edit response policy"
    : "Response policies";
  for (const query of [policies, channels, agents, escalations]) {
    if (query.isPending)
      return <div className="grid gap-6"><PageHeader title={heading} /><LoadingState label="Loading response policies" /></div>;
    if (query.isError)
      return <div className="grid gap-6"><PageHeader title={heading} /><ErrorState error={query.error} onRetry={() => { void query.refetch(); }} /></div>;
  }
  if (!policies.data || !channels.data || !agents.data || !escalations.data)
    return null;
  if (policyId) {
    const policy = policies.data.policies.find((item) => item.id === policyId);
    if (policyId !== "new" && !policy)
      return (
        <div className="grid gap-6"><PageHeader title={heading} actions={<Button asChild variant="outline"><Link to={path("assistant", "policies")}>All policies</Link></Button>} />
          <EmptyState
            title="Policy not found"
            description="Choose a policy from this account’s response policies."
          />
        </div>
      );
    if (policyId === "new" && !manage)
      return (
        <div className="grid gap-6"><PageHeader title={heading} actions={<Button asChild variant="outline"><Link to={path("assistant", "policies")}>All policies</Link></Button>} />
          <EmptyState
            title="Only admins can create policies"
            description="Ask an account owner or admin to create a response policy."
          />
        </div>
      );
    return (
      <div className="grid gap-6"><PageHeader title={policy?.name ?? heading} description="Choose who responds. This behavior is shared by every channel using this policy." actions={<Button asChild variant="outline"><Link to={path("assistant", "policies")}>All policies</Link></Button>} />
        <ResponsePolicyEditor
          key={policyId}
          policy={policy}
          escalations={escalations.data}
          agents={agents.data.agents}
          channels={channels.data}
          configured={policies.data.configured}
          manage={manage}
        />
      </div>
    );
  }
  return (
    <div className="grid gap-6"><PageHeader title={heading} description="Choose fixed answers, optional AI, and when approval is required. Each channel selects one policy; several channels can share the same policy." actions={manage ? <Button asChild><Link to={path("assistant", "policies", "new")}><Plus size={16} aria-hidden />New response policy</Link></Button> : null} />
      {policies.data.policies.length ? (
        <Card><CardContent className="p-0">
          <ul className="divide-y divide-border">
            {policies.data.policies.map((policy) => (
              <li key={policy.id}>
                <Link
                  to={path("assistant", "policies", policy.id)}
                  className="flex flex-wrap items-center justify-between gap-4 p-5 text-foreground no-underline hover:bg-muted/50"
                >
                  <div>
                    <h2 className="font-semibold">{policy.name}</h2>
                    <p className="mt-1 text-sm text-muted-foreground">
                      {
                        channels.data.filter(
                          (channel) => channel.handling_policy_id === policy.id,
                        ).length
                      }{" "}
                      channels · {policy.agent_name ?? "AI off"}
                    </p>
                  </div>
                  <Badge variant="secondary">{responseModeLabels[policy.response_mode]}</Badge>
                </Link>
              </li>
            ))}
          </ul>
        </CardContent></Card>
      ) : (
        <EmptyState
          icon={<ShieldCheck size={22} aria-hidden />}
          title="Choose how your team responds"
          description="Create a policy for human replies or AI assistance, then select it on a channel."
          action={
            manage ? (
              <Button asChild><Link to={path("assistant", "policies", "new")}>
                Create response policy
              </Link></Button>
            ) : undefined
          }
        />
      )}
    </div>
  );
}
