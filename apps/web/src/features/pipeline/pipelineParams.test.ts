import { describe, expect, it } from "vitest";
import { filtersToView, parseFilters, parseLayout, withFilters } from "./pipelineParams";

const OWNER = "0b6d3a52-6c1f-4c35-9a52-3d1f0e6b8a11";

describe("pipeline params", () => {
  it("reads valid filters from the URL", () => {
    const params = new URLSearchParams({ stage: "proposal", owner: OWNER, currency: "eur", q: "  acme " });
    expect(parseFilters(params)).toEqual({ stage: "proposal", owner: OWNER, currency: "EUR", query: "acme" });
  });

  it("drops values the API would reject", () => {
    const params = new URLSearchParams({ stage: "closed", owner: "bob", currency: "EURO" });
    expect(parseFilters(params)).toEqual({ stage: "", owner: "", currency: "", query: "" });
    expect(parseFilters(new URLSearchParams({ owner: "unassigned" })).owner).toBe("unassigned");
  });

  it("writes filters, keeps unrelated params and clears the applied view", () => {
    const current = new URLSearchParams({ layout: "list", view: "v1", stage: "new" });
    const next = withFilters(current, { stage: "", owner: "unassigned", currency: "", query: "acme" });
    expect(next.toString()).toBe("layout=list&owner=unassigned&q=acme");
  });

  it("records the view id when a saved view is applied", () => {
    const next = withFilters(new URLSearchParams(), { stage: "won", owner: "", currency: "", query: "" }, "v2");
    expect(next.get("view")).toBe("v2");
    expect(next.get("stage")).toBe("won");
  });

  it("defaults to the board layout", () => {
    expect(parseLayout(new URLSearchParams())).toBe("board");
    expect(parseLayout(new URLSearchParams({ layout: "list" }))).toBe("list");
  });

  it("saves only the filters that are set", () => {
    expect(filtersToView({ stage: "new", owner: "", currency: "USD", query: "" })).toEqual({ stage: "new", currency: "USD" });
  });
});
