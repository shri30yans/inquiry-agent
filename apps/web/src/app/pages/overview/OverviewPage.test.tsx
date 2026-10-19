import { screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import type { Channel } from "@/shared/api/channelTypes";
import { mockApi } from "@/test/mockApi";
import { renderInWorkspace } from "@/test/render";
import type { AttentionItem, HomeAnalytics } from "./components/api";
import { OverviewPage } from "./OverviewPage";

const base = "/app";

const analytics: HomeAnalytics = {
  period_days: 7,
  conversations: { active: 9, open: 4, needs_attention: 1, unassigned: 2 },
  drafts: { created: 8, sent: 5, edited: 0, rejected: 1, send_rate_percent: 83.3 },
};

const escalation: AttentionItem = {
  id: "e1",
  conversation_id: "c1",
  channel: "whatsapp",
  subject: "",
  status: "needs_attention",
  contact_name: "Ana Diaz",
  contact_address: "+15550100",
  assignee_user_id: null,
  assignee_name: "",
  reason: "Message matched escalation rule: Refunds",
  created_at: new Date(Date.now() - 7_200_000).toISOString(),
  sla_due_at: new Date(Date.now() - 600_000).toISOString(),
};

const brokenChannel: Channel = {
  id: "ch1",
  channel: "email",
  provider: "imap",
  status: "active",
  name: "Support",
  address: "support@acme.test",
  capabilities: {},
  created_at: "2026-10-01T00:00:00Z",
  inbox_status: "connected",
  outbox_status: "needs_attention",
  handling_policy_id: "policy-1",
  handling_policy_name: "Support handling",
  handling_response_mode: "draft_only",
  handling_agent_id: "agent-1",
  handling_agent_name: "Support Agent",
};

function routes(overrides: Record<string, unknown> = {}) {
  const bodies: Record<string, unknown> = {
    "GET /api/analytics": analytics,
    "GET /api/escalations": [escalation],
    "GET /api/channels": [brokenChannel],
    "GET /api/handling-policies": {
      policies: [{ id: "policy-1", name: "Support handling", response_mode: "draft_only", escalation_rule_ids: ["r1"] }],
      configured: true,
      can_manage: true,
    },
    "GET /api/knowledge": { items: [], can_manage: true },
    "GET /api/escalation-rules": [{ id: "r1", enabled: true }],
    "GET /api/workflows": { items: [], can_manage: true },
    "GET /api/workspace-health": {
      failed_automation_runs: [],
      uncertain_replies: [{ message_id: "m9", conversation_id: "c9", sent_at: "2026-10-12T00:00:00Z" }],
      mailbox_sync_problems: [],
      drafts_not_generated: 0,
    },
    ...overrides,
  };
  return Object.fromEntries(Object.entries(bodies).map(([key, body]) => [key, () => ({ body })]));
}

describe("OverviewPage", () => {
  it("links each attention count to the matching list", async () => {
    mockApi(routes());
    renderInWorkspace(<OverviewPage />);

    expect(screen.getByRole("heading", { name: "Today", level: 1 })).toBeInTheDocument();
    expect(await screen.findByRole("link", { name: /Ana Diaz/ })).toHaveAttribute("href", `${base}/inbox/c1`);
    expect(screen.getByRole("link", { name: /^Needs attention\s*1/ })).toHaveAttribute("href", `${base}/inbox/attention`);
    expect(screen.getByRole("link", { name: /^Overdue SLAs\s*1/ })).toHaveAttribute("href", `${base}/inbox/attention?filter=overdue`);
    expect(await screen.findByRole("link", { name: /^Unassigned\s*2/ })).toHaveAttribute("href", `${base}/inbox?assignee=unassigned`);
    expect(screen.getByRole("link", { name: /^Open\s*4/ })).toHaveAttribute("href", `${base}/inbox?status=open`);
  });

  it("shows what needs fixing, draft activity and the remaining setup steps", async () => {
    mockApi(routes());
    renderInWorkspace(<OverviewPage />);

    expect(await screen.findByText("Outbox connection failed", { exact: false })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Fix: Support" })).toHaveAttribute("href", `${base}/channels`);
    expect(screen.getByRole("link", { name: "Review: Reply delivery is uncertain" })).toHaveAttribute("href", `${base}/inbox/c9`);
    expect(await screen.findByText("Sent", { selector: "dt" })).toBeInTheDocument();
    expect(screen.getByText("83%")).toBeInTheDocument();

    await screen.findByRole("heading", { name: "Finish setting up" });
    expect(screen.getByText("2 of 3 core steps done.")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Publish knowledge" })).toHaveAttribute("href", `${base}/assistant/knowledge`);
    expect(screen.getByRole("link", { name: "Connect a channel" })).toBeInTheDocument();
    expect(screen.getAllByRole("img", { name: "Done:" })).toHaveLength(3);
    expect(screen.getByText(/Connect a channel/)).toBeInTheDocument();
  });

  it("invites setup on an empty workspace without inventing numbers", async () => {
    mockApi(
      routes({
        "GET /api/analytics": { ...analytics, conversations: { active: 0, open: 0, needs_attention: 0, unassigned: 0 }, drafts: { created: 0, sent: 0, edited: 0, rejected: 0, send_rate_percent: null } },
        "GET /api/escalations": [],
        "GET /api/channels": [],
        "GET /api/handling-policies": {
          policies: [],
          configured: false,
          can_manage: true,
        },
        "GET /api/escalation-rules": [],
      }),
    );
    renderInWorkspace(<OverviewPage />);

    expect(await screen.findByText("Nothing is escalated")).toBeInTheDocument();
    expect(await screen.findByText("No channels yet")).toBeInTheDocument();
    expect(await screen.findByText("No AI response policy enabled")).toBeInTheDocument();
    expect(await screen.findByText("0 of 3 core steps done.")).toBeInTheDocument();
  });
});
