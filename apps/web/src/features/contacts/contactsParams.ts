import type { SavedViewFilters } from "@/features/saved-views/api";

/** The directory search and applied saved view live in the URL beside the selected contact. */
export const PARAM = { query: "q", view: "view" } as const;

export const MAX_QUERY = 120;

export function parseQuery(params: URLSearchParams): string {
  return (params.get(PARAM.query) ?? "").trim().slice(0, MAX_QUERY);
}

/** Returns params with the search set (or removed) and the saved view replaced. */
export function withSearch(params: URLSearchParams, query: string, viewId = ""): URLSearchParams {
  const next = new URLSearchParams(params);
  const trimmed = query.trim().slice(0, MAX_QUERY);
  if (trimmed) next.set(PARAM.query, trimmed);
  else next.delete(PARAM.query);
  if (viewId) next.set(PARAM.view, viewId);
  else next.delete(PARAM.view);
  return next;
}

export function queryFromView(filters: SavedViewFilters): string {
  return (filters.query ?? "").trim().slice(0, MAX_QUERY);
}

export function queryToView(query: string): SavedViewFilters {
  return query ? { query } : {};
}
