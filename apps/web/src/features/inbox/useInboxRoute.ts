import { useCallback, useMemo } from "react";
import { useParams, useSearchParams } from "react-router";
import { useWorkspace, workspacePath } from "@/features/session/workspace";
import { filtersFromParams, filtersToParams, type InboxFilters } from "./filters";

/**
 * The inbox's URL state: the selected conversation is the route segment and
 * the list filters are search params. Links between conversations keep the
 * filters so the list does not reset when a thread opens.
 */
export function useInboxRoute() {
  const { conversationId = "" } = useParams();
  const [params, setParams] = useSearchParams();
  const workspace = useWorkspace();
  const search = params.toString();

  const filters = useMemo(() => filtersFromParams(new URLSearchParams(search)), [search]);

  const setFilters = useCallback(
    (next: InboxFilters, options: { replace?: boolean } = {}) => {
      setParams(filtersToParams(next), { replace: options.replace ?? false });
    },
    [setParams],
  );

  const conversationHref = useCallback(
    (id: string) => {
      const base = workspacePath(workspace.id, "inbox", id);
      return search ? `${base}?${search}` : base;
    },
    [workspace.id, search],
  );

  return { conversationId, filters, setFilters, conversationHref };
}
