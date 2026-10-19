import { KNOWLEDGE_KINDS, type KnowledgeItem, type KnowledgeKind, type KnowledgeStatus } from "./api";
import { kindLabels } from "./describe";

export type StatusFilter = KnowledgeStatus | "all";
export const STATUS_FILTERS: readonly StatusFilter[] = ["all", "published", "needs_review", "draft", "archived"];

/** The library's filters, kept in the URL so a filtered view can be refreshed and shared. */
export interface KnowledgeFilters {
  status: StatusFilter;
  kind: KnowledgeKind | "all";
  tag: string;
  query: string;
}

export const DEFAULT_FILTERS: KnowledgeFilters = { status: "all", kind: "all", tag: "", query: "" };

export function parseFilters(params: URLSearchParams): KnowledgeFilters {
  const status = params.get("status");
  const kind = params.get("kind");
  return {
    status: STATUS_FILTERS.find((value) => value === status) ?? "all",
    kind: KNOWLEDGE_KINDS.find((value) => value === kind) ?? "all",
    tag: params.get("tag")?.trim() ?? "",
    query: params.get("q") ?? "",
  };
}

/** Writes only non-default filters, leaving unrelated parameters alone. */
export function writeFilters(params: URLSearchParams, filters: KnowledgeFilters): URLSearchParams {
  const next = new URLSearchParams(params);
  const entries: [string, string, string][] = [
    ["status", filters.status, "all"],
    ["kind", filters.kind, "all"],
    ["tag", filters.tag, ""],
    ["q", filters.query, ""],
  ];
  for (const [key, value, fallback] of entries) {
    if (value === fallback) next.delete(key);
    else next.set(key, value);
  }
  return next;
}

export function hasActiveFilters(filters: KnowledgeFilters): boolean {
  return filters.status !== "all" || filters.kind !== "all" || filters.tag !== "" || filters.query.trim() !== "";
}

export function applyFilters(items: KnowledgeItem[], filters: KnowledgeFilters): KnowledgeItem[] {
  const terms = filters.query.trim().toLowerCase().split(/\s+/).filter(Boolean);
  const tag = filters.tag.toLowerCase();
  return items.filter((item) => {
    if (filters.status !== "all" && item.status !== filters.status) return false;
    if (filters.kind !== "all" && item.kind !== filters.kind) return false;
    if (tag && !item.tags.some((value) => value.toLowerCase() === tag)) return false;
    if (!terms.length) return true;
    const haystack = [item.title, item.body, item.source_label, kindLabels[item.kind], ...item.tags].join(" ").toLowerCase();
    return terms.every((term) => haystack.includes(term));
  });
}

export function countByStatus(items: KnowledgeItem[]): Record<StatusFilter, number> {
  const counts: Record<StatusFilter, number> = { all: items.length, published: 0, needs_review: 0, draft: 0, archived: 0 };
  for (const item of items) counts[item.status] += 1;
  return counts;
}

/** Every tag in use, case-insensitively unique, sorted for a picker. */
export function allTags(items: KnowledgeItem[]): string[] {
  const tags = new Map<string, string>();
  for (const item of items) for (const tag of item.tags) if (!tags.has(tag.toLowerCase())) tags.set(tag.toLowerCase(), tag);
  return [...tags.values()].sort((a, b) => a.localeCompare(b));
}
