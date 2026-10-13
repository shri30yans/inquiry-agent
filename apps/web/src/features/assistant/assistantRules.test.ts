import { describe, expect, it } from "vitest";
import type { AssistantSettings } from "./api";
import { assistantStatus, canToggleDrafts, instructionsSize, validateInstructions } from "./assistantRules";

const base: AssistantSettings = { enabled: false, instructions: "", mode: "draft_only", configured: true, can_manage: true };

describe("assistant rules", () => {
  it("measures instructions the way the server does", () => {
    expect(instructionsSize("é")).toBe(2);
    expect(validateInstructions("a".repeat(4000))).toBeUndefined();
    expect(validateInstructions("é".repeat(2001))).toBeDefined();
  });

  it("lets admins switch drafting on only with a model key, and always off", () => {
    expect(canToggleDrafts(base, false)).toBe(true);
    expect(canToggleDrafts({ ...base, configured: false }, false)).toBe(false);
    expect(canToggleDrafts({ ...base, configured: false }, true)).toBe(true);
    expect(canToggleDrafts({ ...base, can_manage: false }, false)).toBe(false);
    expect(canToggleDrafts({ ...base, can_manage: undefined }, false)).toBe(false);
  });

  it("explains a missing model key", () => {
    expect(assistantStatus({ ...base, configured: false })).toMatch(/OPENAI_API_KEY/);
    expect(assistantStatus({ ...base, enabled: true })).toMatch(/on/);
  });
});
