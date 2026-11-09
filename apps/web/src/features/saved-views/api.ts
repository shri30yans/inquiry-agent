import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { inWorkspace, request } from "@/shared/api/client";
import { useWorkspace } from "@/features/session/workspace";

export type SavedViewScope = "inbox" | "pipeline" | "contacts";
export type SavedViewVisibility = "personal" | "shared";

/** Filters accepted by the server; which keys apply depends on the scope. */
export interface SavedViewFilters {
  status?: string;
  channel?: string;
  assignee?: string;
  unread?: boolean;
  tag?: string;
  query?: string;
  priority?: string;
  sort?: string;
  stage?: string;
  owner?: string;
  currency?: string;
}

export interface SavedView {
  id: string;
  scope: SavedViewScope;
  name: string;
  visibility: SavedViewVisibility;
  owner_user_id: string | null;
  created_by: string | null;
  filters: SavedViewFilters;
  created_at: string;
  updated_at: string;
  can_delete: boolean;
}

export interface SavedViewList {
  items: SavedView[];
  can_share: boolean;
}

export interface NewSavedView {
  scope: SavedViewScope;
  name: string;
  visibility: SavedViewVisibility;
  filters: SavedViewFilters;
}

export const savedViewKeys = {
  scope: (workspaceId: string, scope: SavedViewScope) => ["saved-views", workspaceId, scope] as const,
};

export function listSavedViews(workspaceId: string, scope: SavedViewScope): Promise<SavedViewList> {
  return request<SavedViewList>("/saved-views", { query: inWorkspace(workspaceId, { scope }) });
}

export function createSavedView(workspaceId: string, view: NewSavedView): Promise<{ id: string }> {
  return request("/saved-views", { method: "POST", query: inWorkspace(workspaceId), body: view });
}

export async function deleteSavedView(workspaceId: string, id: string): Promise<void> {
  await request(`/saved-views/${encodeURIComponent(id)}`, { method: "DELETE", query: inWorkspace(workspaceId) });
}

/** Saved filter sets for one screen, with create and delete kept in sync with the list. */
export function useSavedViews(scope: SavedViewScope) {
  const { id } = useWorkspace();
  const client = useQueryClient();
  const key = savedViewKeys.scope(id, scope);
  const invalidate = () => client.invalidateQueries({ queryKey: key });

  const list = useQuery({ queryKey: key, queryFn: () => listSavedViews(id, scope) });
  const create = useMutation({ mutationFn: (view: Omit<NewSavedView, "scope">) => createSavedView(id, { ...view, scope }), onSuccess: invalidate });
  const remove = useMutation({ mutationFn: (viewId: string) => deleteSavedView(id, viewId), onSuccess: invalidate });
  return { list, create, remove };
}
