import { createContext, use } from "react";
import type { Workspace } from "./api";

/** Internal tenant scope used by existing data features, supplied by the account session. */
export const WorkspaceContext = createContext<Workspace | null>(null);

/** Compatibility accessor for feature APIs that still scope requests by tenant id. */
export function useWorkspace(): Workspace {
  const accountScope = use(WorkspaceContext);
  if (!accountScope) throw new Error("useWorkspace must be used inside the signed-in account area");
  return accountScope;
}

/** Builds an account-level URL for callers that still pass the internal scope id. */
export function useWorkspacePath(): (...segments: string[]) => string {
  useWorkspace();
  return (...segments) => accountPath(...segments);
}

/** Canonical product URLs never expose tenant ids. */
export function accountPath(...segments: string[]): string {
  const rest = segments.filter(Boolean).map(encodeURIComponent).join("/");
  return `/app${rest ? `/${rest}` : ""}`;
}

/** Kept for feature compatibility; the id is internal and omitted from product URLs. */
export function workspacePath(_workspaceId: string, ...segments: string[]): string {
  return accountPath(...segments);
}
