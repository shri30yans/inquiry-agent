import { describe, expect, it } from "vitest";
import { allTags, applyFilters, countByStatus, DEFAULT_FILTERS, parseFilters, writeFilters } from "./filters";
import { knowledgeItem } from "./fixtures";

const items = [
  knowledgeItem({ id: "a", title: "Delivery time", tags: ["Shipping"] }),
  knowledgeItem({ id: "b", title: "Refund policy", kind: "policy", status: "draft", tags: ["refunds", "shipping"], body: "Refunds within 30 days." }),
  knowledgeItem({ id: "c", title: "Old prices", kind: "pricing", status: "archived", tags: [] }),
];

describe("knowledge filters", () => {
  it("parses known values and falls back for unknown ones", () => {
    expect(parseFilters(new URLSearchParams("status=draft&kind=policy&tag=vip&q=refund"))).toEqual({ status: "draft", kind: "policy", tag: "vip", query: "refund" });
    expect(parseFilters(new URLSearchParams("status=deleted&kind=secret"))).toEqual(DEFAULT_FILTERS);
  });

  it("writes only non-default values and keeps other parameters", () => {
    const params = writeFilters(new URLSearchParams("other=1&status=draft"), { ...DEFAULT_FILTERS, query: "refund" });
    expect(params.toString()).toBe("other=1&q=refund");
  });

  it("matches every search word across title, body, kind and tags", () => {
    expect(applyFilters(items, { ...DEFAULT_FILTERS, query: "refund 30" }).map((item) => item.id)).toEqual(["b"]);
    expect(applyFilters(items, { ...DEFAULT_FILTERS, query: "pricing" }).map((item) => item.id)).toEqual(["c"]);
  });

  it("filters by status, kind and tag case-insensitively", () => {
    expect(applyFilters(items, { ...DEFAULT_FILTERS, tag: "shipping" }).map((item) => item.id)).toEqual(["a", "b"]);
    expect(applyFilters(items, { ...DEFAULT_FILTERS, status: "archived" }).map((item) => item.id)).toEqual(["c"]);
    expect(applyFilters(items, { ...DEFAULT_FILTERS, kind: "policy", status: "published" })).toEqual([]);
  });

  it("counts statuses and lists unique tags", () => {
    expect(countByStatus(items)).toEqual({ all: 3, published: 1, needs_review: 0, draft: 1, archived: 1 });
    expect(allTags(items)).toEqual(["refunds", "Shipping"]);
  });
});
