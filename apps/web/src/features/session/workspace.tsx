import { createContext, use } from "react";
import type { Workspace } from "./api";

export const WorkspaceContext = createContext<Workspace | null>(null);

/** The workspace named in the current URL. Only valid inside a workspace route. */
export function useWorkspace(): Workspace {
  const workspace = use(WorkspaceContext);
  if (!workspace) throw new Error("useWorkspace must be used inside a workspace route");
  return workspace;
}

/** Builds an absolute path inside the current workspace, e.g. path("inbox", id). */
export function useWorkspacePath(): (...segments: string[]) => string {
  const { id } = useWorkspace();
  return (...segments) => workspacePath(id, ...segments);
}

export function workspacePath(workspaceId: string, ...segments: string[]): string {
  const rest = segments.filter(Boolean).map(encodeURIComponent).join("/");
  return `/app/${encodeURIComponent(workspaceId)}${rest ? `/${rest}` : ""}`;
}
