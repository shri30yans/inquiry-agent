import { describe, expect, it } from "vitest";
import { reconcileProblem } from "./ReconcileForm";

describe("reconcileProblem", () => {
  it("requires an explicit outcome", () => {
    expect(reconcileProblem("", "Checked Sent folder")).toMatch(/delivered or failed/);
  });

  it("requires a reason within the server limit", () => {
    expect(reconcileProblem("failed", "  ")).toMatch(/how you confirmed/);
    expect(reconcileProblem("failed", "x".repeat(1001))).toMatch(/1000/);
  });

  it("accepts an outcome with a reason", () => {
    expect(reconcileProblem("delivered", "Customer replied")).toBeNull();
  });
});
