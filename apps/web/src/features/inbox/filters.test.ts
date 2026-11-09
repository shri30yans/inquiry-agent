import { describe, expect, it } from "vitest";
import {
  emptyFilters,
  filtersFromParams,
  filtersFromSavedView,
  filtersToApiQuery,
  filtersToParams,
  filtersToSavedView,
  hasRefinements,
  panelFilterCount,
  sameFilters,
  type InboxFilters,
} from "./filters";

const full: InboxFilters = { status: "needs_attention", channel: "email", assignee: "unassigned", unread: true, tag: "vip", query: "refund", priority: "", sort: "recent" };

describe("URL params", () => {
  it("round-trips every filter", () => {
    expect(filtersFromParams(filtersToParams(full))).toEqual(full);
  });

  it("round-trips priority and ordering through the URL and saved-view model", () => {
    const filters = { ...emptyFilters, priority: "urgent" as const, sort: "priority" as const };
    expect(filtersFromParams(filtersToParams(filters))).toEqual(filters);
    expect(filtersToApiQuery(filters)).toMatchObject({ priority: "urgent", sort: "priority" });
    expect(filtersFromSavedView(filtersToSavedView(filters))).toEqual(filters);
  });

  it("omits defaults so an unfiltered inbox has a clean URL", () => {
    expect(filtersToParams(emptyFilters).toString()).toBe("");
  });

  it("uses q for the search text", () => {
    expect(filtersToParams({ ...emptyFilters, query: "late order" }).toString()).toBe("q=late+order");
  });

  it("round-trips the website channel filter through URLs, API queries, and saved views", () => {
    const filters = { ...emptyFilters, channel: "website" as const };
    expect(filtersFromParams(filtersToParams(filters))).toEqual(filters);
    expect(filtersToApiQuery(filters).channel).toBe("website");
    expect(filtersFromSavedView(filtersToSavedView(filters))).toEqual(filters);
  });

  it("ignores values the API would reject", () => {
    const filters = filtersFromParams(new URLSearchParams("status=bogus&channel=sms&unread=yes"));
    expect(filters).toEqual(emptyFilters);
  });

  it("trims and caps free text to the server limits", () => {
    const filters = filtersFromParams(new URLSearchParams({ tag: ` ${"t".repeat(50)} `, q: "x".repeat(200) }));
    expect(filters.tag).toHaveLength(40);
    expect(filters.query).toHaveLength(160);
  });
});

describe("filtersToApiQuery", () => {
  it("maps filters to GET /conversations parameters", () => {
    expect(filtersToApiQuery(full)).toEqual({ status: "needs_attention", channel: "email", assignee: "unassigned", unread: "true", tag: "vip", q: "refund", priority: undefined, sort: undefined });
  });

  it("sends nothing for the defaults", () => {
    expect(Object.values(filtersToApiQuery(emptyFilters)).every((value) => value === undefined)).toBe(true);
  });
});

describe("saved views", () => {
  it("round-trips through saved view filters", () => {
    expect(filtersFromSavedView(filtersToSavedView(full))).toEqual(full);
  });

  it("treats a missing or 'all' status as the All tab", () => {
    expect(filtersFromSavedView({}).status).toBe("all");
    expect(filtersFromSavedView({ status: "all" }).status).toBe("all");
  });

  it("matches a view regardless of surrounding whitespace", () => {
    expect(sameFilters({ ...full, query: " refund " }, full)).toBe(true);
    expect(sameFilters({ ...full, unread: false }, full)).toBe(false);
  });
});

describe("refinement summaries", () => {
  it("counts panel filters but not the search or status", () => {
    expect(panelFilterCount(full)).toBe(4);
    expect(panelFilterCount({ ...emptyFilters, status: "open", query: "x" })).toBe(0);
  });

  it("reports whether anything beyond the status narrows the list", () => {
    expect(hasRefinements({ ...emptyFilters, status: "open" })).toBe(false);
    expect(hasRefinements({ ...emptyFilters, query: "x" })).toBe(true);
  });
});
