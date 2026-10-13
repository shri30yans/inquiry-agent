import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { inWorkspace, request } from "@/shared/api/client";
import type { Role } from "@/features/session/api";
import { useWorkspace } from "@/features/session/workspace";
import { memberKeys, type Member } from "@/features/members/api";

export interface InviteLink {
  id: string;
  role: Role;
  note: string;
  created_at: string;
  expires_at: string;
}

/** Returned once at creation; `url` carries the bearer token. */
export interface CreatedInviteLink extends InviteLink {
  url: string;
}

export interface Team {
  members: Member[];
  invite_links: InviteLink[];
  can_manage: boolean;
}

export const teamKeys = {
  all: (workspaceId: string) => ["team", workspaceId] as const,
};

export function getTeam(workspaceId: string): Promise<Team> {
  return request<Team>("/team", { query: inWorkspace(workspaceId) });
}

export function createInviteLink(workspaceId: string, role: Role, note: string): Promise<CreatedInviteLink> {
  return request<CreatedInviteLink>("/invite-links", { method: "POST", query: inWorkspace(workspaceId), body: { role, note } });
}

export async function revokeInviteLink(workspaceId: string, id: string): Promise<void> {
  await request(`/invite-links/${encodeURIComponent(id)}`, { method: "DELETE", query: inWorkspace(workspaceId) });
}

export async function changeMemberRole(workspaceId: string, userId: string, role: Role): Promise<void> {
  await request(`/members/${encodeURIComponent(userId)}`, { method: "PATCH", query: inWorkspace(workspaceId), body: { role } });
}

export async function removeMember(workspaceId: string, userId: string): Promise<void> {
  await request(`/members/${encodeURIComponent(userId)}`, { method: "DELETE", query: inWorkspace(workspaceId) });
}

export function useTeam() {
  const { id } = useWorkspace();
  return useQuery({ queryKey: teamKeys.all(id), queryFn: () => getTeam(id) });
}

/** Team mutations refresh both the team view and the member pickers used elsewhere. */
export function useTeamMutations() {
  const { id } = useWorkspace();
  const client = useQueryClient();
  const refresh = async () => {
    await Promise.all([
      client.invalidateQueries({ queryKey: teamKeys.all(id) }),
      client.invalidateQueries({ queryKey: memberKeys.all(id) }),
    ]);
  };
  return {
    createLink: useMutation({ mutationFn: ({ role, note }: { role: Role; note: string }) => createInviteLink(id, role, note), onSuccess: refresh }),
    revokeLink: useMutation({ mutationFn: (linkId: string) => revokeInviteLink(id, linkId), onSuccess: refresh }),
    changeRole: useMutation({ mutationFn: ({ userId, role }: { userId: string; role: Role }) => changeMemberRole(id, userId, role), onSuccess: refresh }),
    remove: useMutation({ mutationFn: (userId: string) => removeMember(id, userId), onSuccess: refresh }),
  };
}

export const roleLabels: Record<Role, string> = {
  owner: "Owner",
  admin: "Admin",
  agent: "Agent",
};

export const roleDescriptions: Record<Role, string> = {
  owner: "Everything, including who belongs to the workspace",
  admin: "Configures channels, assistant, knowledge and automations",
  agent: "Works conversations, contacts and the pipeline",
};
