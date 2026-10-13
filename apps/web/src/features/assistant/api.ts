import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { inWorkspace, request } from "@/shared/api/client";
import { useWorkspace } from "@/features/session/workspace";

/** Mirrors assistantSettingsResponse in internal/httpapi/contracts.go. */
export interface AssistantSettings {
  enabled: boolean;
  instructions: string;
  /** The assistant only proposes drafts; people send. */
  mode: "draft_only";
  /** Whether the server has a model API key. */
  configured: boolean;
  /** Present on reads; absent from the save response. */
  can_manage?: boolean;
}

export interface AssistantSettingsInput {
  enabled: boolean;
  instructions: string;
}

export const assistantKeys = {
  settings: (workspaceId: string) => ["assistant", workspaceId] as const,
};

export function getAssistantSettings(workspaceId: string): Promise<AssistantSettings> {
  return request<AssistantSettings>("/assistant", { query: inWorkspace(workspaceId) });
}

export function saveAssistantSettings(workspaceId: string, input: AssistantSettingsInput): Promise<AssistantSettings> {
  return request<AssistantSettings>("/assistant", { method: "POST", query: inWorkspace(workspaceId), body: input });
}

export function useAssistantSettings() {
  const { id } = useWorkspace();
  return useQuery({ queryKey: assistantKeys.settings(id), queryFn: () => getAssistantSettings(id) });
}

export function useSaveAssistantSettings() {
  const { id } = useWorkspace();
  const client = useQueryClient();
  return useMutation({
    mutationFn: (input: AssistantSettingsInput) => saveAssistantSettings(id, input),
    // The save response omits can_manage, so keep the permission from the last read.
    onSuccess: (saved) => {
      client.setQueryData<AssistantSettings>(assistantKeys.settings(id), (current) => ({ ...saved, can_manage: current?.can_manage }));
    },
  });
}
