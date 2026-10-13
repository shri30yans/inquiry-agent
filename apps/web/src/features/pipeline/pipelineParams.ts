import type { SavedViewFilters } from "@/features/saved-views/api";
import type { LeadFilters } from "./api";
import { isLeadStage } from "./stages";

/**
 * The pipeline keeps everything that decides what is on screen in the URL:
 * filters, the applied saved view, the layout and the open lead dialog.
 */
export const PARAM = {
  stage: "stage",
  owner: "owner",
  currency: "currency",
  query: "q",
  view: "view",
  layout: "layout",
  lead: "lead",
} as const;

export type Layout = "board" | "list";

/** The `lead` param value that opens the create dialog. */
export const NEW_LEAD = "new";

const MAX_QUERY = 160;
const CURRENCY = /^[A-Z]{3}$/;
const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

export const EMPTY_FILTERS: LeadFilters = { stage: "", owner: "", currency: "", query: "" };

/** Reads filters, dropping values the API would reject so a bad link still loads. */
export function parseFilters(params: URLSearchParams): LeadFilters {
  return normalizeFilters({
    stage: params.get(PARAM.stage) ?? "",
    owner: params.get(PARAM.owner) ?? "",
    currency: params.get(PARAM.currency) ?? "",
    query: params.get(PARAM.query) ?? "",
  });
}

export function parseLayout(params: URLSearchParams): Layout {
  return params.get(PARAM.layout) === "list" ? "list" : "board";
}

interface RawFilters {
  stage?: string | undefined;
  owner?: string | undefined;
  currency?: string | undefined;
  query?: string | undefined;
}

export function normalizeFilters(raw: RawFilters): LeadFilters {
  const stage = raw.stage?.trim() ?? "";
  const owner = raw.owner?.trim() ?? "";
  const currency = raw.currency?.trim().toUpperCase() ?? "";
  return {
    stage: isLeadStage(stage) ? stage : "",
    owner: owner === "unassigned" || UUID.test(owner) ? owner : "",
    currency: CURRENCY.test(currency) ? currency : "",
    query: (raw.query ?? "").trim().slice(0, MAX_QUERY),
  };
}

/** Writes filters into the params, clearing any applied saved view. */
export function withFilters(params: URLSearchParams, filters: LeadFilters, viewId = ""): URLSearchParams {
  return withParams(params, {
    [PARAM.stage]: filters.stage,
    [PARAM.owner]: filters.owner,
    [PARAM.currency]: filters.currency,
    [PARAM.query]: filters.query,
    [PARAM.view]: viewId,
  });
}

/** Returns a copy of params with each key set, or removed when its value is empty. */
export function withParams(params: URLSearchParams, updates: Record<string, string>): URLSearchParams {
  const next = new URLSearchParams(params);
  for (const [key, value] of Object.entries(updates)) {
    if (value) next.set(key, value);
    else next.delete(key);
  }
  return next;
}

export function hasFilters(filters: LeadFilters): boolean {
  return Object.values(filters).some(Boolean);
}

export function filtersFromView(view: SavedViewFilters): LeadFilters {
  return normalizeFilters(view);
}

export function filtersToView(filters: LeadFilters): SavedViewFilters {
  const view: SavedViewFilters = {};
  if (filters.stage) view.stage = filters.stage;
  if (filters.owner) view.owner = filters.owner;
  if (filters.currency) view.currency = filters.currency;
  if (filters.query) view.query = filters.query;
  return view;
}
