import { describe, expect, it } from "vitest";
import { parseQuery, queryFromView, queryToView, withSearch } from "./contactsParams";

describe("contacts params", () => {
  it("reads and trims the search", () => {
    expect(parseQuery(new URLSearchParams({ q: "  acme " }))).toBe("acme");
    expect(parseQuery(new URLSearchParams({ q: "x".repeat(200) }))).toHaveLength(120);
  });

  it("sets the search and replaces the applied view", () => {
    const next = withSearch(new URLSearchParams({ view: "v1", q: "old" }), "new");
    expect(next.toString()).toBe("q=new");
    expect(withSearch(new URLSearchParams(), "vip", "v2").toString()).toBe("q=vip&view=v2");
    expect(withSearch(new URLSearchParams({ q: "x" }), " ").toString()).toBe("");
  });

  it("maps the search to and from saved view filters", () => {
    expect(queryToView("")).toEqual({});
    expect(queryToView("vip")).toEqual({ query: "vip" });
    expect(queryFromView({ query: " vip " })).toBe("vip");
  });
});
