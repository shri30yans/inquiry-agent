import { useCallback, useMemo } from "react";
import { useSearchParams } from "react-router";
import type { SavedView } from "@/features/saved-views/api";
import type { LeadFilters } from "./api";
import { EMPTY_FILTERS, PARAM, filtersFromView, parseFilters, parseLayout, withFilters, withParams, type Layout } from "./pipelineParams";

/** Pipeline screen state stored in the URL, with typed setters. */
export function usePipelineParams() {
  const [params, setParams] = useSearchParams();
  const filters = useMemo(() => parseFilters(params), [params]);

  const setFilters = useCallback(
    (change: Partial<LeadFilters>) => {
      setParams((current) => withFilters(current, { ...parseFilters(current), ...change }), { replace: true });
    },
    [setParams],
  );

  const applyView = useCallback(
    (view: SavedView | null) => {
      setParams((current) => (view ? withFilters(current, filtersFromView(view.filters), view.id) : withFilters(current, EMPTY_FILTERS)));
    },
    [setParams],
  );

  const markViewSaved = useCallback(
    (viewId: string) => {
      setParams((current) => withParams(current, { [PARAM.view]: viewId }), { replace: true });
    },
    [setParams],
  );

  const setLayout = useCallback(
    (layout: Layout) => {
      setParams((current) => withParams(current, { [PARAM.layout]: layout === "list" ? "list" : "" }), { replace: true });
    },
    [setParams],
  );

  const setOpenLead = useCallback(
    (lead: string) => {
      setParams((current) => withParams(current, { [PARAM.lead]: lead }));
    },
    [setParams],
  );

  /** A search string that opens the given lead (or "new"), keeping the current filters. */
  const leadSearch = useCallback((lead: string) => `?${withParams(params, { [PARAM.lead]: lead }).toString()}`, [params]);

  return {
    filters,
    layout: parseLayout(params),
    viewId: params.get(PARAM.view) ?? "",
    openLead: params.get(PARAM.lead) ?? "",
    setFilters,
    applyView,
    markViewSaved,
    setLayout,
    setOpenLead,
    leadSearch,
  };
}
