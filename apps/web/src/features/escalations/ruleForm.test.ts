import { describe, expect, it } from "vitest";
import { emptyRuleDraft, slaSummary, validateRule } from "./ruleForm";

describe("validateRule", () => {
  it("trims text and converts numbers into the API request", () => {
    const result = validateRule({ name: " Urgent ", matchText: " asap ", assigneeUserId: "u1", priority: "200", slaMinutes: "30" });
    expect(result).toEqual({
      ok: true,
      rule: { name: "Urgent", match_text: "asap", assignee_user_id: "u1", priority: 200, sla_minutes: 30 },
    });
  });

  it("requires a name and phrase", () => {
    const result = validateRule(emptyRuleDraft);
    expect(result.ok).toBe(false);
    if (!result.ok) {
      expect(result.errors.name).toBeDefined();
      expect(result.errors.matchText).toBeDefined();
      expect(result.errors.priority).toBeUndefined();
    }
  });

  it("enforces the server's length and range limits", () => {
    const result = validateRule({ name: "x".repeat(121), matchText: "y".repeat(201), assigneeUserId: "", priority: "1001", slaMinutes: "10081" });
    expect(result.ok).toBe(false);
    if (!result.ok) expect(Object.keys(result.errors).sort()).toEqual(["matchText", "name", "priority", "slaMinutes"]);
  });

  it("rejects blank, negative and fractional numbers", () => {
    for (const value of ["", "-1", "1.5", "ten"]) {
      const result = validateRule({ ...emptyRuleDraft, name: "a", matchText: "b", slaMinutes: value });
      expect(result.ok).toBe(false);
    }
  });

  it("accepts the boundaries", () => {
    expect(validateRule({ ...emptyRuleDraft, name: "a", matchText: "b", priority: "0", slaMinutes: "10080" }).ok).toBe(true);
  });
});

describe("slaSummary", () => {
  it("describes disabled and active SLAs", () => {
    expect(slaSummary(0)).toBe("No SLA");
    expect(slaSummary(45)).toBe("SLA 45m");
  });
});
