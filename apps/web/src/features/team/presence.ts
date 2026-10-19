import { useEffect } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { inWorkspace, request } from "@/shared/api/client";
import { useWorkspace } from "@/features/session/workspace";

export type PresenceStatus = "available" | "away";

export interface TeamPresence {
  user_id: string;
  display_name: string;
  email: string;
  role: string;
  status: PresenceStatus;
  available: boolean;
  last_seen_at: string | null;
}

const presenceKey = (workspaceId: string) => ["presence", workspaceId] as const;

export function useTeamPresence() {
  const { id } = useWorkspace();
  return useQuery({
    queryKey: presenceKey(id),
    queryFn: () => request<TeamPresence[]>("/presence", { query: inWorkspace(id) }),
    refetchInterval: 30_000,
  });
}

export function usePresenceStatus() {
  const { id } = useWorkspace();
  const client = useQueryClient();
  return useMutation({
    mutationFn: (status: PresenceStatus) => request<undefined>("/presence/status", { method: "PUT", query: inWorkspace(id), body: { status } }),
    onSuccess: async () => { await client.invalidateQueries({ queryKey: presenceKey(id) }); },
  });
}

export function usePresenceHeartbeat(workspaceId: string) {
  useEffect(() => {
    const beat = () => {
      if (document.visibilityState === "visible") {
        void request<undefined>("/presence/heartbeat", { method: "POST", query: inWorkspace(workspaceId) }).catch((error: unknown) => {
          console.error("Unable to record teammate presence.", error);
        });
      }
    };
    beat();
    const interval = window.setInterval(beat, 60_000);
    document.addEventListener("visibilitychange", beat);
    return () => {
      window.clearInterval(interval);
      document.removeEventListener("visibilitychange", beat);
    };
  }, [workspaceId]);
}
