import { useQuery } from "@tanstack/react-query";
import { inWorkspace, request } from "./client";
import type { Channel } from "./channelTypes";

export const channelKeys = {
  all: (workspaceId: string) => ["channels", workspaceId] as const,
};

export function listChannels(workspaceId: string): Promise<Channel[]> {
  return request<Channel[]>("/channels", { query: inWorkspace(workspaceId) });
}

export function useChannelList(workspaceId: string) {
  return useQuery({
    queryKey: channelKeys.all(workspaceId),
    queryFn: () => listChannels(workspaceId),
  });
}
