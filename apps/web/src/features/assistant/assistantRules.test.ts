import { describe, expect, it } from "vitest";
import { instructionsSize, validateHandoffMessage, validateInstructions } from "./assistantRules";

describe("assistant settings validation", () => {
  it("measures instructions the way the server does", () => {
    expect(instructionsSize("é")).toBe(2);
    expect(validateInstructions("a".repeat(4000))).toBeUndefined();
    expect(validateInstructions("é".repeat(2001))).toBeDefined();
  });

  it("requires handoff text within the database character limit", () => {
    expect(validateHandoffMessage("  ")).toMatch(/enter/i);
    expect(validateHandoffMessage("ready")).toBeUndefined();
    expect(validateHandoffMessage("🙂".repeat(500))).toBeUndefined();
    expect(validateHandoffMessage("🙂".repeat(501))).toMatch(/500 characters/);
  });
});
