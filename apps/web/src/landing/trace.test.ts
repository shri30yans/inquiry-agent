import { describe, expect, it } from "vitest";
import { demoInquiries } from "./demo-inquiries";
import { resolveMessage } from "./handling";
import { STAGE_COUNT, traceFor } from "./trace";

const states = (id: string) => traceFor(resolveMessage(demoInquiries.find((item) => item.id === id)?.message ?? "")).map((step) => step.state);

describe("traceFor", () => {
  it("always has one step per stage and exactly one owner or none", () => {
    for (const inquiry of demoInquiries) {
      const steps = traceFor(resolveMessage(inquiry.message));
      expect(steps).toHaveLength(STAGE_COUNT);
      expect(steps.filter((step) => step.state === "owner").length).toBeLessThanOrEqual(1);
    }
  });

  it("stops at the first stage that can own the message", () => {
    expect(states("refund")).toEqual(["owner", "skipped", "skipped"]);
    expect(states("move")).toEqual(["passed", "owner", "skipped"]);
    expect(states("first")).toEqual(["passed", "passed", "owner"]);
  });

  it("shows every stage as checked when nothing approved covers the question", () => {
    expect(states("under16")).toEqual(["passed", "passed", "passed"]);
  });
});
