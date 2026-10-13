import { inWorkspace, request } from "@/shared/api/client";

export interface Notification {
  id: string;
  conversation_id: string;
  title: string;
  body: string;
  created_at: string;
  read_at: string | null;
}

export const notificationKeys = {
  all: (workspaceId: string) => ["notifications", workspaceId] as const,
};

export function listNotifications(workspaceId: string): Promise<Notification[]> {
  return request<Notification[]>("/notifications", { query: inWorkspace(workspaceId) });
}

export async function markNotificationRead(workspaceId: string, id: string): Promise<void> {
  await request(`/notifications/${encodeURIComponent(id)}/read`, { method: "POST", query: inWorkspace(workspaceId) });
}
