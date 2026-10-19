import { describe, expect, it } from "vitest";
import { blankDefinition } from "./definition";
import type { AutomationDraft } from "./draftReducer";
import { automationDetailsSchema, hasIssues, issueCount, validateDraft } from "./validation";

function draft(overrides: Partial<AutomationDraft> = {}): AutomationDraft {
  return { name: "Urgent", description: "", definition: blankDefinition(["email"]), ...overrides };
}

describe("validateDraft", () => {
  it("validates message rule details with the form schema", () => {
    expect(automationDetailsSchema.safeParse({ name: "  ", description: "" }).success).toBe(false);
    expect(automationDetailsSchema.safeParse({ name: "Urgent", description: "x".repeat(2001) }).success).toBe(false);
  });

  it("accepts the blank rule once named", () => {
    expect(hasIssues(validateDraft(draft()))).toBe(false);
  });

  it("requires a name and a channel", () => {
    const issues = validateDraft(draft({ name: "  ", definition: blankDefinition([]) }));
    expect(issues.name).toBeDefined();
    expect(issues.channels).toBeDefined();
    expect(issueCount(issues)).toBe(2);
  });

  it("flags empty and overlong condition text", () => {
    const definition = {
      ...blankDefinition(),
      conditions: [
        { key: "condition_1", field: "message_body" as const, op: "contains" as const, value: " " },
        { key: "condition_2", field: "subject" as const, op: "equals" as const, value: "x".repeat(301) },
      ],
    };
    const issues = validateDraft(draft({ definition }));
    expect(Object.keys(issues.conditions)).toEqual(["condition_1", "condition_2"]);
  });

  it("requires an assignee and checks it is still a member", () => {
    const definition = { ...blankDefinition(), actions: [{ key: "a", type: "assign_conversation" as const, user_id: "" }] };
    expect(validateDraft(draft({ definition })).actions.a).toMatch(/choose who/i);
    const gone = { ...definition, actions: [{ key: "a", type: "assign_conversation" as const, user_id: "u-gone" }] };
    expect(validateDraft(draft({ definition: gone }), new Set(["u1"])).actions.a).toMatch(/no longer an active member/);
  });

  it("allows only one escalation per branch and checks the SLA range", () => {
    const definition = {
      ...blankDefinition(),
      actions: [
        { key: "a", type: "escalate_conversation" as const, reason: "One", sla_minutes: 10081 },
        { key: "b", type: "escalate_conversation" as const, reason: "Two" },
      ],
    };
    const issues = validateDraft(draft({ definition }));
    expect(issues.actions.a).toMatch(/between 0 and 10080/);
    expect(issues.actions.b).toMatch(/only once/);
  });
});
