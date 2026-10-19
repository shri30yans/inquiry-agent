import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { inWorkspace, request } from "@/shared/api/client";
import { useWorkspace } from "@/features/session/workspace";

export type HandlingResponseMode = "human" | "draft_only" | "safe_auto";

export interface KnownAnswer {
  name: string;
  phrases: string[];
  reply: string;
}

export interface HandlingPolicy {
  revision: number;
  known_answers: KnownAnswer[];
  escalation_rule_ids: string[];
  is_system_default: boolean;
  id: string;
  name: string;
  response_mode: HandlingResponseMode;
  handoff_message: string;
  agent_id: string | null;
  agent_name: string | null;
  configured: boolean;
}

export interface HandlingPolicyList {
  policies: HandlingPolicy[];
  configured: boolean;
  can_manage: boolean;
}

export type HandlingPolicyInput = Pick<
  HandlingPolicy,
  | "name"
  | "response_mode"
  | "handoff_message"
  | "agent_id"
  | "known_answers"
  | "escalation_rule_ids"
>;

export const handlingKeys = {
  list: (workspaceId: string) => ["handling-policies", workspaceId] as const,
};

export function useHandlingPolicies() {
  const { id } = useWorkspace();
  return useQuery({
    queryKey: handlingKeys.list(id),
    queryFn: () =>
      request<HandlingPolicyList>("/handling-policies", {
        query: inWorkspace(id),
      }),
  });
}

function invalidateHandling(
  client: ReturnType<typeof useQueryClient>,
  workspaceId: string,
) {
  void client.invalidateQueries({ queryKey: handlingKeys.list(workspaceId) });
  void client.invalidateQueries({ queryKey: ["channels", workspaceId] });
  void client.invalidateQueries({ queryKey: ["home", workspaceId] });
}

export function useSaveHandlingPolicy() {
  const { id } = useWorkspace();
  const client = useQueryClient();
  return useMutation({
    mutationFn: ({
      policyId,
      input,
      expectedRevision,
    }: {
      policyId?: string;
      expectedRevision?: number;
      input: HandlingPolicyInput;
    }) =>
      policyId
        ? request<HandlingPolicy>(`/handling-policies/${policyId}`, {
            method: "PUT",
            query: inWorkspace(id),
            body: { ...input, expected_revision: expectedRevision },
          })
        : request<HandlingPolicy>("/handling-policies", {
            method: "POST",
            query: inWorkspace(id),
            body: input,
          }),
    onSuccess: () => {
      invalidateHandling(client, id);
    },
  });
}

export function useAssignChannelPolicy() {
  const { id } = useWorkspace();
  const client = useQueryClient();
  return useMutation({
    mutationFn: ({
      channelId,
      policyId,
    }: {
      channelId: string;
      policyId: string;
    }) =>
      request<unknown>(`/channels/${channelId}/handling-policy`, {
        method: "PUT",
        query: inWorkspace(id),
        body: { policy_id: policyId },
      }),
    onSuccess: () => {
      invalidateHandling(client, id);
    },
  });
}
