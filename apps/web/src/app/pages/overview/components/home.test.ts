import { describe, expect, it } from "vitest";
import type { Channel } from "@/shared/api/channelTypes";
import type { SetupInputs } from "./home";
import type { WorkspaceHealth } from "./api";
import { attentionTitle, channelProblems, countOverdue, fixItems, setupSteps, slaStatus } from "./home";

function channel(overrides: Partial<Channel>): Channel {
  return {
    id: "ch1",
    channel: "email",
    provider: "imap",
    status: "active",
    name: "Support",
    address: "support@acme.test",
    capabilities: {},
    created_at: "2026-10-01T00:00:00Z",
    inbox_status: "connected",
    outbox_status: "connected",
    handling_policy_id: "p1",
    handling_policy_name: "Human handling",
    handling_response_mode: "human",
    handling_agent_id: null,
    handling_agent_name: null,
    ...overrides,
  };
}

describe("channelProblems", () => {
  it("ignores healthy and deliberately disabled channels", () => {
    expect(channelProblems([channel({}), channel({ id: "2", status: "disabled", inbox_status: "needs_attention" })])).toEqual([]);
  });

  it("reports each failing email direction", () => {
    const [entry] = channelProblems([channel({ status: "needs_attention", inbox_status: "needs_attention", outbox_status: "needs_attention" })]);
    expect(entry?.problems).toEqual(["Inbox connection failed", "Outbox connection failed"]);
  });

  it("reports unverified email inboxes and WhatsApp numbers", () => {
    const problems = channelProblems([
      channel({ status: "unverified", inbox_status: "not_connected", outbox_status: "not_connected" }),
      channel({ id: "wa", channel: "whatsapp", status: "unverified", inbox_status: "not_connected", outbox_status: "not_connected" }),
      channel({ id: "wa2", channel: "whatsapp", status: "needs_attention", inbox_status: "not_connected", outbox_status: "not_connected" }),
    ]);
    expect(problems.map((entry) => entry.problems)).toEqual([["Inbox not verified yet"], ["Not verified yet"], ["Connection check failed"]]);
  });

  it("does not treat an unlinked outbox as broken", () => {
    expect(channelProblems([channel({ outbox_status: "not_connected" })])).toEqual([]);
  });
});

describe("setupSteps", () => {
  const empty: SetupInputs = {
    channels: [],
    handling: { policies: [], configured: true, can_manage: true },
    knowledge: { items: [], can_manage: true },
    rules: [],
    automations: { items: [], can_manage: true },
  };

  it("starts with every step to do", () => {
    expect(setupSteps(empty).filter((step) => step.done)).toEqual([]);
  });

  it("derives each step from stored state", () => {
    const steps = setupSteps({
      channels: [channel({ outbox_status: "not_connected" })],
      handling: { ...empty.handling, policies: [{ id: "p1", name: "Support", response_mode: "safe_auto", escalation_rule_ids: ["r1"] }] },
      knowledge: { items: [{ id: "k1", status: "draft" }, { id: "k2", status: "published" }], can_manage: true },
      rules: [{ id: "r1", enabled: true }],
      automations: { items: [{ id: "w1", status: "paused" }], can_manage: true },
    });
    expect(Object.fromEntries(steps.map((step) => [step.id, step.done]))).toEqual({
      channel: true,
      outbox: false,
      handling: true,
      knowledge: true,
      escalation: true,
      automation: false,
    });
  });

  it("requires an assigned policy and accepts human handling as configured", () => {
    const handling: SetupInputs["handling"] = { ...empty.handling, policies: [{ id: "p1", name: "Support", response_mode: "human", escalation_rule_ids: [] }] };
    const done = (channels: Channel[]) => setupSteps({ ...empty, handling, channels }).find((step) => step.id === "handling")?.done;
    expect(done([])).toBe(false);
    expect(done([channel({ handling_policy_id: "unused" })])).toBe(false);
    expect(done([channel({})])).toBe(true);
    expect(done([channel({ status: "disabled" })])).toBe(false);
  });

  it("requires escalation rules to be selected on an assigned policy", () => {
    const steps = setupSteps({ ...empty, channels: [channel({})], rules: [{ id: "r1", enabled: true }], handling: { ...empty.handling, policies: [{ id: "p1", name: "Support", response_mode: "human", escalation_rule_ids: [] }] } });
    expect(steps.find((step) => step.id === "escalation")?.done).toBe(false);
  });

  it("counts a verified WhatsApp number as able to send", () => {
    const steps = setupSteps({ ...empty, channels: [channel({ channel: "whatsapp", inbox_status: "not_connected", outbox_status: "not_connected" })] });
    expect(steps.find((step) => step.id === "outbox")?.done).toBe(true);
  });

  it("counts an active website API as available for team replies", () => {
    const steps = setupSteps({ ...empty, channels: [channel({ channel: "website", address: "website-channel" })] });
    expect(steps.find((step) => step.id === "outbox")?.done).toBe(true);
  });

  it("links each step to where it is completed", () => {
    expect(setupSteps(empty).map((step) => step.to.join("/"))).toEqual([
      "channels",
      "channels",
      "assistant/policies",
      "assistant/knowledge",
      "assistant/escalations",
      "assistant/rules",
    ]);
  });
});

describe("SLA helpers", () => {
  const now = new Date("2026-10-13T12:00:00Z");

  it("describes due and overdue escalations", () => {
    expect(slaStatus({ sla_due_at: null }, now)).toBeNull();
    expect(slaStatus({ sla_due_at: "2026-10-13T12:30:00Z" }, now)).toEqual({ text: "Due in 30m", overdue: false });
    expect(slaStatus({ sla_due_at: "2026-10-13T11:50:00Z" }, now)).toEqual({ text: "Overdue by 10m", overdue: true });
  });

  it("counts overdue items and names contacts", () => {
    const base = { id: "e", conversation_id: "c", channel: "email", subject: "Hi", status: "needs_attention", contact_name: "", contact_address: "x@y.z", assignee_user_id: null, assignee_name: "", reason: "r", created_at: "2026-10-13T10:00:00Z" };
    expect(countOverdue([{ ...base, sla_due_at: "2026-10-13T11:00:00Z" }, { ...base, sla_due_at: null }], now)).toBe(1);
    expect(attentionTitle(base)).toBe("x@y.z");
  });
});

describe("fixItems", () => {
  const healthy: WorkspaceHealth = { failed_automation_runs: [], uncertain_replies: [], mailbox_sync_problems: [], drafts_not_generated: 0 };

  it("is empty when nothing is broken", () => {
    expect(fixItems([], healthy)).toEqual([]);
  });

  it("lists uncertain replies first and links each item to where it is fixed", () => {
    const items = fixItems([], {
      failed_automation_runs: [{ run_id: "r1", workflow_id: "w1", workflow_name: "Route pricing", conversation_id: null, error: "", started_at: "2026-10-12T00:00:00Z" }],
      uncertain_replies: [{ message_id: "m1", conversation_id: "c1", sent_at: "2026-10-12T00:00:00Z" }],
      mailbox_sync_problems: [{ account_id: "a1", address: "sales@example.com", status: "error", consecutive_failures: 3, last_attempt_at: null, detail: "login rejected" }],
      drafts_not_generated: 2,
    });

    expect(items.map((item) => item.to)).toEqual([["inbox", "c1"], ["channels"], ["assistant", "rules", "w1"], ["channels"]]);
    expect(items[1]?.detail).toBe("3 failed attempts in a row: login rejected");
    expect(items[2]?.detail).toBe("A run did not complete.");
    expect(items[3]?.title).toBe("2 conversations have no AI draft");
  });
});
