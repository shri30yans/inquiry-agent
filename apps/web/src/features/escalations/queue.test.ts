import { describe, expect, it } from "vitest";
import type { EscalationQueueItem } from "./api";
import { contactLabel, filterQueue, parseFilter, parseView, slaLabel, slaState, summarizeQueue } from "./queue";

const now = new Date("2026-10-13T12:00:00Z");

function item(overrides: Partial<EscalationQueueItem>): EscalationQueueItem {
  return {
    id: "e1",
    conversation_id: "c1",
    channel: "email",
    subject: "Order",
    status: "needs_attention",
    contact_name: "",
    contact_address: "",
    assignee_user_id: null,
    assignee_name: "",
    reason: "Message matched escalation rule: Urgent",
    rule_name: "Urgent",
    created_at: "2026-10-13T10:00:00Z",
    sla_due_at: null,
    ...overrides,
  };
}

describe("URL parsing", () => {
  it("defaults to the active view and the unfiltered queue", () => {
    expect(parseView(null)).toBe("active");
    expect(parseView("bogus")).toBe("active");
    expect(parseView("history")).toBe("history");
    expect(parseFilter(null)).toBe("all");
    expect(parseFilter("overdue")).toBe("overdue");
    expect(parseFilter("unassigned")).toBe("unassigned");
    expect(parseFilter("mine")).toBe("all");
  });
});

describe("slaState", () => {
  it("reports no SLA when the escalation has none", () => {
    expect(slaState(item({}), now)).toEqual({ kind: "none" });
  });

  it("counts down to a future deadline", () => {
    const state = slaState(item({ sla_due_at: "2026-10-13T12:45:00Z" }), now);
    expect(state).toEqual({ kind: "due", minutes: 45 });
    expect(slaLabel(state)).toBe("Due in 45m");
  });

  it("marks a passed deadline as overdue, including the exact due moment", () => {
    expect(slaLabel(slaState(item({ sla_due_at: "2026-10-13T10:00:00Z" }), now))).toBe("Overdue by 2.0h");
    expect(slaState(item({ sla_due_at: "2026-10-13T12:00:00Z" }), now).kind).toBe("overdue");
  });

  it("stops the clock once the conversation leaves Needs attention", () => {
    expect(slaState(item({ status: "resolved", sla_due_at: "2026-10-13T10:00:00Z" }), now).kind).toBe("settled");
  });
});

describe("queue summary and filters", () => {
  const items = [
    item({ id: "a", sla_due_at: "2026-10-13T11:00:00Z" }),
    item({ id: "b", sla_due_at: "2026-10-13T13:00:00Z", assignee_user_id: "u1", assignee_name: "Ana" }),
    item({ id: "c", assignee_user_id: "u2" }),
  ];

  it("counts overdue and unassigned escalations", () => {
    expect(summarizeQueue(items, now)).toEqual({ total: 3, overdue: 1, unassigned: 1 });
  });

  it("filters by overdue SLA or missing owner", () => {
    expect(filterQueue(items, "overdue", now).map((entry) => entry.id)).toEqual(["a"]);
    expect(filterQueue(items, "unassigned", now).map((entry) => entry.id)).toEqual(["a"]);
    expect(filterQueue(items, "all", now)).toHaveLength(3);
  });
});

describe("contactLabel", () => {
  it("prefers the contact name, then address, then subject", () => {
    expect(contactLabel({ contact_name: "Ana", contact_address: "a@x.io", subject: "Hi" })).toBe("Ana");
    expect(contactLabel({ contact_name: "", contact_address: "a@x.io", subject: "Hi" })).toBe("a@x.io");
    expect(contactLabel({ contact_name: "", contact_address: "", subject: "Hi" })).toBe("Hi");
    expect(contactLabel({ contact_name: "", contact_address: "", subject: "" })).toBe("Unknown contact");
  });
});
