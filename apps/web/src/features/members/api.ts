import { useQuery } from "@tanstack/react-query";
import { inWorkspace, request } from "@/shared/api/client";
import type { Role } from "@/features/session/api";
import { useWorkspace } from "@/features/session/workspace";

export interface Member {
  id: string;
  display_name: string;
  email: string;
  role: Role;
}

export const memberKeys = {
  all: (workspaceId: string) => ["members", workspaceId] as const,
};

export function listMembers(workspaceId: string): Promise<Member[]> {
  return request<Member[]>("/members", { query: inWorkspace(workspaceId) });
}

/** Active teammates in the current workspace, for assignment and ownership pickers. */
export function useMembers() {
  const { id } = useWorkspace();
  return useQuery({ queryKey: memberKeys.all(id), queryFn: () => listMembers(id), staleTime: 5 * 60_000 });
}

export function memberName(member: Pick<Member, "display_name" | "email">): string {
  return member.display_name || member.email;
}
