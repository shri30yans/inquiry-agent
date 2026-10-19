import { describe, expect, it } from "vitest";
import type { TestSegment, TestSource, ToolStep } from "./api";
import { citationNumbers, decisionView, formatElapsed, orderSources, splitAroundQuote, toolRuns } from "./presentation";

const fact = (entry_id: string): TestSegment => ({ kind: "fact", text: "t", entry_id, quote: "q", issues: [] });
const courtesy: TestSegment = { kind: "courtesy", text: "Hi", entry_id: "", quote: "", issues: [] };

describe("decisionView", () => {
  it("never calls a reply sent when the policy only drafts", () => {
    expect(decisionView("send", true).tone).toBe("success");
    expect(decisionView("send", false).label).toMatch(/keeps drafts/);
  });
  it("labels held replies as not sent", () => {
    expect(decisionView("hold", true)).toMatchObject({ tone: "warning", replyTitle: "Proposed reply (not sent)" });
  });
});

describe("toolRuns", () => {
  it("collapses a call's state changes into one line with its final state", () => {
    const steps: ToolStep[] = [
      { call_id: "a", name: "knowledge_search", state: "requested" },
      { call_id: "a", name: "knowledge_search", state: "executed" },
      { call_id: "a", name: "knowledge_search", state: "confirmed" },
      { call_id: "b", name: "handoff_to_human", state: "requested" },
    ];
    expect(toolRuns(steps).map((run) => [run.name, run.state])).toEqual([["knowledge_search", "confirmed"], ["handoff_to_human", "requested"]]);
  });
});

describe("citations", () => {
  it("numbers entries by first use and lists unused entries last", () => {
    const numbers = citationNumbers([courtesy, fact("b"), fact("a"), fact("b")]);
    expect([...numbers]).toEqual([["b", 1], ["a", 2]]);
    const sources = ["a", "unused", "b"].map((id): TestSource => ({ id, title: id, version: 1, body: "", cited: id !== "unused" }));
    expect(orderSources(sources, numbers).map((source) => source.id)).toEqual(["b", "a", "unused"]);
  });
});

describe("splitAroundQuote", () => {
  it("finds the quote regardless of case", () => {
    expect(splitAroundQuote("We are open Monday to Friday. Closed Sundays.", "monday to friday")).toEqual({ before: "We are open ", quoted: "Monday to Friday", after: ". Closed Sundays." });
  });
  it("returns null when the quote is missing or empty", () => {
    expect(splitAroundQuote("We are open.", "never said")).toBeNull();
    expect(splitAroundQuote("We are open.", "  ")).toBeNull();
  });
});

describe("formatElapsed", () => {
  it("uses milliseconds below a second and seconds above", () => {
    expect(formatElapsed(420)).toBe("420 ms");
    expect(formatElapsed(3210)).toBe("3.2 s");
  });
});
