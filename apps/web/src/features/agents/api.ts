import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { inWorkspace, request } from "@/shared/api/client";
import { useWorkspace } from "@/features/session/workspace";

export interface Agent {
  revision: number;
  active_version: number;
  id: string;
  name: string;
  instructions: string;
  safety_rules: string;
  configured: boolean;
}

export interface AgentList {
  agents: Agent[];
  configured: boolean;
  can_manage: boolean;
}

export type AgentInput = Pick<Agent, "name" | "instructions" | "safety_rules">;
export interface AgentVersion { version:number; name:string; instructions:string; safety_rules:string; knowledge_versions:Array<{id:string;version:number}>; author:string; published_at:string; active:boolean }

export const agentKeys = {
  list: (accountId: string) => ["agents", accountId] as const,
  versions: (accountId:string, agentId:string) => ["agents",accountId,agentId,"versions"] as const,
};

export function useAgents() {
  const { id } = useWorkspace();
  return useQuery({
    queryKey: agentKeys.list(id),
    queryFn: () => request<AgentList>("/agents", { query: inWorkspace(id) }),
  });
}

export function useAgentVersions(agentId:string){const {id}=useWorkspace();return useQuery({queryKey:agentKeys.versions(id,agentId),queryFn:()=>request<{versions:AgentVersion[]}>(`/agents/${agentId}/versions`,{query:inWorkspace(id)}),enabled:Boolean(agentId)});}

function useAgentAction<TInput,TOutput>(action:(agentId:string,input:TInput,org:string)=>Promise<TOutput>){const {id}=useWorkspace();const client=useQueryClient();return useMutation({mutationFn:({agentId,input}:{agentId:string;input:TInput})=>action(agentId,input,id),onSuccess:async(_data,variables)=>{await Promise.all([client.invalidateQueries({queryKey:agentKeys.list(id)}),client.invalidateQueries({queryKey:agentKeys.versions(id,variables.agentId)})]);}});}
export function usePublishAgent(){return useAgentAction<{expected_revision:number},{version:number;message:string}>((agentId,input,org)=>request(`/agents/${agentId}/publish`,{method:"POST",query:inWorkspace(org),body:input}));}
export function useRollbackAgent(){return useAgentAction<{version:number},{active_version:number}>((agentId,input,org)=>request(`/agents/${agentId}/rollback`,{method:"POST",query:inWorkspace(org),body:input}));}

export function useSaveAgent() {
  const { id } = useWorkspace();
  const client = useQueryClient();
  return useMutation({
    mutationFn: ({
      agentId,
      input,
      expectedRevision,
    }: {
      agentId?: string;
      expectedRevision?: number;
      input: AgentInput;
    }) =>
      agentId
        ? request<Agent>(`/agents/${agentId}`, {
            method: "PUT",
            query: inWorkspace(id),
            body: { ...input, expected_revision: expectedRevision },
          })
        : request<Agent>("/agents", {
            method: "POST",
            query: inWorkspace(id),
            body: input,
          }),
    onSuccess: async () => {
      await Promise.all([
        client.invalidateQueries({ queryKey: agentKeys.list(id) }),
        client.invalidateQueries({ queryKey: ["handling-policies", id] }),
        client.invalidateQueries({ queryKey: ["channels", id] }),
        client.invalidateQueries({ queryKey: ["home", id] }),
      ]);
    },
  });
}
