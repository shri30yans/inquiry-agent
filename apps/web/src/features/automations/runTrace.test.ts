import { describe, expect, it } from "vitest";
import type { WorkflowRun } from "./api";
import { actionOutcome, branchSummary, findAction, readTrace } from "./runTrace";

const definition: WorkflowRun["definition"] = {
  schema: "inbound.v1",
  trigger: { type: "inbound_message", channels: ["email"] },
  match_mode: "all",
  conditions: null,
  actions: [{ key: "then_action_1", type: "create_lead", title: "Lead" }],
  else_actions: [{ key: "else_action_1", type: "escalate_conversation", reason: "Check" }],
};

describe("run traces", () => {
  it("treats an empty trace as no recorded evaluation", () => {
    expect(readTrace({ trace: {} })).toBeNull();
    expect(readTrace({ trace: { branch: "none", conditions: [] } })).toEqual({ branch: "none", conditions: [] });
  });

  it("finds actions from either branch of the run's own definition", () => {
    expect(findAction({ definition }, "else_action_1")?.type).toBe("escalate_conversation");
    expect(findAction({ definition }, "missing")).toBeUndefined();
  });

  it("explains outcomes that are not obvious from the status", () => {
    expect(actionOutcome({ key: "k", type: "create_lead", status: "succeeded", output: { created: false } })).toMatch(/already had an open lead/);
    expect(actionOutcome({ key: "k", type: "assign_conversation", status: "rolled_back" })).toMatch(/Undone/);
    expect(actionOutcome({ key: "k", type: "assign_conversation", status: "failed", error: "conversation is no longer available" })).toBe("conversation is no longer available");
    expect(actionOutcome({ key: "k", type: "assign_conversation", status: "succeeded", output: { changed: true } })).toBeUndefined();
  });

  it("explains skipped runs on channels the rule does not watch", () => {
    const input = { channel: "whatsapp", subject: "", body: "hi" };
    expect(branchSummary({ branch: "none", conditions: [] }, { definition, input })).toMatch(/channel this rule does not watch/);
    expect(branchSummary({ branch: "then", conditions: [] }, { definition, input: { ...input, channel: "email" } })).toMatch(/matched/);
  });
});
