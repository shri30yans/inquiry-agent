import { useChannels } from "@/features/channels/api";
import { useHandlingPolicies, type HandlingPolicy } from "@/features/handling/api";
import { EscalationRulesSettings, type RulePolicyUsage, type RulePolicyUsageState } from "@/features/escalations/EscalationRulesSettings";
import { PageHeader } from "@/shared/ui/page-header";
import type { Channel } from "@/shared/api/channelTypes";

export function EscalationSettingsPage() {
  const channels = useChannels();
  const policies = useHandlingPolicies();
  const usage = getUsageState(channels.data, channels.isSuccess, channels.isError, channels.refetch, policies.data?.policies, policies.isSuccess, policies.isError, policies.refetch);

  return (
    <div className="grid gap-6 p-4 sm:p-6"><PageHeader title="Escalations" description="Set the phrases that need a person, assign an owner, and choose a response deadline. Select each rule in the reply behavior where it should apply." />
      <EscalationRulesSettings usage={usage} />
    </div>
  );
}

function getUsageState(
  channels: Channel[] | undefined,
  channelsReady: boolean,
  channelsFailed: boolean,
  refetchChannels: () => unknown,
  policies: HandlingPolicy[] | undefined,
  policiesReady: boolean,
  policiesFailed: boolean,
  refetchPolicies: () => unknown,
): RulePolicyUsageState {
  if (channelsFailed || policiesFailed) {
    return { status: "error", retry: () => { void refetchChannels(); void refetchPolicies(); } };
  }
  if (!channelsReady || !policiesReady || !channels || !policies) return { status: "loading" };
  return { status: "ready", byRuleId: buildPolicyUsage(policies, channels) };
}

function buildPolicyUsage(policies: HandlingPolicy[], channels: Channel[]): Record<string, RulePolicyUsage> {
  const selectedPolicies = new Map<string, Map<string, HandlingPolicy>>();
  for (const policy of policies) {
    for (const ruleId of policy.escalation_rule_ids) {
      const byId = selectedPolicies.get(ruleId) ?? new Map<string, HandlingPolicy>();
      byId.set(policy.id, policy);
      selectedPolicies.set(ruleId, byId);
    }
  }

  return Object.fromEntries([...selectedPolicies].map(([ruleId, byId]) => {
    const attached = [...byId.values()];
    const activePolicyIds = new Set(attached.map((policy) => policy.id));
    return [ruleId, {
      policies: attached.map(({ id, name }) => ({ id, name })),
      activeChannelCount: channels.filter((channel) => channel.status === "active" && activePolicyIds.has(channel.handling_policy_id)).length,
    }];
  }));
}
