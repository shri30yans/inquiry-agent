import { createContext, use } from "react";
import type { Workspace } from "./api";

/** Internal tenant scope used by existing data features, supplied by the account session. */
export const WorkspaceContext = createContext<Workspace | null>(null);

/** Returns the active account scope used by feature data requests. */
export function useWorkspace(): Workspace {
  const accountScope = use(WorkspaceContext);
  if (!accountScope) throw new Error("useWorkspace must be used inside the signed-in account area");
  return accountScope;
}

/** Builds an account URL while requiring an active account scope. */
export function useAccountPath(): (...segments: string[]) => string {
  useWorkspace();
  return (...segments) => accountPath(...segments);
}

/** Canonical product URLs never expose tenant ids. */
export function accountPath(...segments: string[]): string {
  const rest = segments.filter(Boolean).map(encodeURIComponent).join("/");
  return `/app${rest ? `/${rest}` : ""}`;
}
