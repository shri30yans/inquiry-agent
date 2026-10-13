import { describe, expect, it } from "vitest";
import { emptyEscalation, KEEP_ASSIGNEE, toEscalationRequest, validateEscalation } from "./escalation";

describe("validateEscalation", () => {
  it("requires a reason", () => {
    expect(validateEscalation({ ...emptyEscalation, reason: "  " }).reason).toBeDefined();
  });

  it("rejects reasons over 500 characters", () => {
    expect(validateEscalation({ ...emptyEscalation, reason: "x".repeat(501) }).reason).toBeDefined();
  });

  it.each(["", "-1", "10081", "1.5", "abc"])("rejects an SLA of %j", (slaMinutes) => {
    expect(validateEscalation({ ...emptyEscalation, reason: "Refund", slaMinutes }).slaMinutes).toBeDefined();
  });

  it("accepts a valid escalation", () => {
    expect(validateEscalation({ reason: "Refund", assignee: "", slaMinutes: "60" })).toEqual({});
  });
});

describe("toEscalationRequest", () => {
  it("sends null to keep the current assignee", () => {
    expect(toEscalationRequest({ reason: " Refund ", assignee: KEEP_ASSIGNEE, slaMinutes: "30" })).toEqual({
      reason: "Refund",
      assignee_user_id: null,
      sla_minutes: 30,
    });
  });

  it("sends an empty id to unassign", () => {
    expect(toEscalationRequest({ reason: "Refund", assignee: "", slaMinutes: "0" }).assignee_user_id).toBe("");
  });
});
