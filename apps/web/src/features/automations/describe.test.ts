import { describe, expect, it } from "vitest";
import { describeAction, describeCondition, formatSla, summarizeEvaluation } from "./describe";

const nameOf = (id: string) => (id === "u1" ? "Priya" : "a former teammate");

describe("describe", () => {
  it("phrases conditions and actions plainly", () => {
    expect(describeCondition({ field: "subject", op: "equals", value: "Refund" })).toBe("Email subject is exactly “Refund”");
    expect(describeAction({ key: "a", type: "escalate_conversation", reason: "Angry", sla_minutes: 90, user_id: "u1" }, nameOf)).toBe("Escalate: Angry · respond within 1h 30min · assign to Priya");
    expect(describeAction({ key: "b", type: "assign_conversation", user_id: "" }, nameOf)).toMatch(/not chosen/);
  });

  it("formats SLAs", () => {
    expect(formatSla(45)).toBe("45 min");
    expect(formatSla(120)).toBe("2h");
    expect(formatSla(2880)).toBe("2d");
  });

  it("summarises which way a simulation went", () => {
    expect(summarizeEvaluation({ should_run: true, branch: "then", actions: [] }, "email", true).title).toMatch(/^Matches/);
    expect(summarizeEvaluation({ should_run: true, branch: "else", actions: [] }, "email", true).title).toMatch(/otherwise/);
    expect(summarizeEvaluation({ should_run: false, branch: "none", actions: null }, "whatsapp", false).title).toMatch(/doesn’t run on WhatsApp/);
    expect(summarizeEvaluation({ should_run: false, branch: "none", actions: null }, "email", true).title).toMatch(/Nothing would happen/);
  });
});
