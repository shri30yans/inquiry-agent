import type { Query } from "@/shared/api/client";
import type { ChannelKind } from "@/features/channels/api";
import type { SavedViewFilters } from "@/features/saved-views/api";
import type { ConversationStatus } from "./api";

/** The status tabs. "all" lists every conversation that is not archived. */
export type StatusFilter = "all" | ConversationStatus;

/**
 * The inbox list filters. They live in the URL search params so a filtered
 * inbox survives refresh and can be shared; the selected conversation is the
 * route segment.
 */
export interface InboxFilters {
  status: StatusFilter;
  channel: ChannelKind | "";
  /** A member id, "unassigned", or "" for anyone. */
  assignee: string;
  unread: boolean;
  tag: string;
  query: string;
}

export const emptyFilters: InboxFilters = { status: "all", channel: "", assignee: "", unread: false, tag: "", query: "" };

/** Server limits from GET /conversations. */
export const TAG_MAX_LENGTH = 40;
export const SEARCH_MAX_LENGTH = 160;

const statuses: readonly StatusFilter[] = ["all", "open", "waiting_customer", "pending_approval", "needs_attention", "resolved", "archived"];

function parseStatus(value: string | null | undefined): StatusFilter {
  return statuses.find((status) => status === value) ?? "all";
}

export function parseChannel(value: string | null | undefined): InboxFilters["channel"] {
  return value === "email" || value === "whatsapp" || value === "website" ? value : "";
}

const URL_KEYS = { status: "status", channel: "channel", assignee: "assignee", unread: "unread", tag: "tag", query: "q" } as const;

/** Reads filters from the URL, ignoring values the API would reject. */
export function filtersFromParams(params: URLSearchParams): InboxFilters {
  return {
    status: parseStatus(params.get(URL_KEYS.status)),
    channel: parseChannel(params.get(URL_KEYS.channel)),
    assignee: params.get(URL_KEYS.assignee)?.trim() ?? "",
    unread: params.get(URL_KEYS.unread) === "true",
    tag: (params.get(URL_KEYS.tag) ?? "").trim().slice(0, TAG_MAX_LENGTH),
    query: (params.get(URL_KEYS.query) ?? "").trim().slice(0, SEARCH_MAX_LENGTH),
  };
}

/** Writes filters to search params, omitting defaults so URLs stay short. */
export function filtersToParams(filters: InboxFilters): URLSearchParams {
  const params = new URLSearchParams();
  if (filters.status !== "all") params.set(URL_KEYS.status, filters.status);
  if (filters.channel) params.set(URL_KEYS.channel, filters.channel);
  if (filters.assignee) params.set(URL_KEYS.assignee, filters.assignee);
  if (filters.unread) params.set(URL_KEYS.unread, "true");
  if (filters.tag.trim()) params.set(URL_KEYS.tag, filters.tag.trim());
  if (filters.query.trim()) params.set(URL_KEYS.query, filters.query.trim());
  return params;
}

/** The GET /conversations query for a set of filters. */
export function filtersToApiQuery(filters: InboxFilters): Query {
  return {
    status: filters.status === "all" ? undefined : filters.status,
    channel: filters.channel || undefined,
    assignee: filters.assignee || undefined,
    unread: filters.unread ? "true" : undefined,
    tag: filters.tag.trim() || undefined,
    q: filters.query.trim() || undefined,
  };
}

export function filtersFromSavedView(saved: SavedViewFilters): InboxFilters {
  return {
    status: parseStatus(saved.status),
    channel: parseChannel(saved.channel),
    assignee: saved.assignee ?? "",
    unread: Boolean(saved.unread),
    tag: saved.tag ?? "",
    query: saved.query ?? "",
  };
}

export function filtersToSavedView(filters: InboxFilters): SavedViewFilters {
  return {
    status: filters.status,
    channel: filters.channel,
    assignee: filters.assignee,
    unread: filters.unread,
    tag: filters.tag.trim(),
    query: filters.query.trim(),
  };
}

export function sameFilters(a: InboxFilters, b: InboxFilters): boolean {
  return filtersToParams(a).toString() === filtersToParams(b).toString();
}

/** True when anything other than the status tab narrows the list. */
export function hasRefinements(filters: InboxFilters): boolean {
  return Boolean(filters.channel || filters.assignee || filters.unread || filters.tag.trim() || filters.query.trim());
}

/** Number of refinements held in the collapsible filter panel (search excluded). */
export function panelFilterCount(filters: InboxFilters): number {
  return [filters.channel, filters.assignee, filters.unread, filters.tag.trim()].filter(Boolean).length;
}
