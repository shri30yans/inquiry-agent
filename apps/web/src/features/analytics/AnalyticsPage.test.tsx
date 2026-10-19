import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { mockApi } from "@/test/mockApi";
import { renderInWorkspace } from "@/test/render";
import type { Analytics } from "./api";
import { AnalyticsPage } from "./AnalyticsPage";

function analytics(days: number, overrides: Partial<Analytics["drafts"]> = {}): Analytics {
  return {
    period_days: days,
    conversations: {
      active: 12,
      open: 7,
      needs_attention: 2,
      unassigned: 3,
      inbound_messages: days * 2,
      inbound_by_channel: days === 7 ? {} : { email: 40, whatsapp: 20 },
      resolved: 5,
      average_first_response_minutes: 42,
      average_resolution_hours: null,
    },
    escalations: { created: 4, missed_slas: 1 },
    drafts: { created: 10, sent: 6, edited: 0, rejected: 2, send_rate_percent: 75, ...overrides },
    leads: { created: 3, won: 0, lost: 0, win_rate_percent: null },
    handled_by: { known_answer: 1, agent: 2, teammate: 3, handed_off: 4, no_reply: 5 },
    handoffs: { count: 4, median_reply_minutes: 12 },
    knowledge_gaps: { open: 2, resolved: 1 },
    outbound: { confirmed: 3, failed: 1, dead: 0 },
    contact_capture: { shown: 2, answered: 1, skipped: 1 },
    follow_up: { completed: 1, missed: 2 },
    channel_health: [{ channel: "email", last_inbound_at: "2026-10-17T08:00:00Z", failed_or_unknown: 1 }],
  };
}

function metricValue(label: string): string | null {
  const term = screen.getByText(label, { selector: "dt" });
  return term.nextElementSibling?.textContent ?? null;
}

describe("AnalyticsPage", () => {
  it("shows an API error when a required analytics field is missing", async () => {
    const malformed: Partial<Analytics> = analytics(30);
    delete malformed.handled_by;
    mockApi({ "GET /api/analytics": { body: malformed } });
    renderInWorkspace(<AnalyticsPage />, { path: "analytics" });

    expect(await screen.findByText("The server returned an invalid response for /analytics.")).toBeInTheDocument();
    expect(screen.queryByRole("heading", { name: "AI replies" })).not.toBeInTheDocument();
  });

  it("shows each metric group for the default 30-day period", async () => {
    const requests = mockApi({ "GET /api/analytics": ({ url }) => ({ body: analytics(Number(url.searchParams.get("days"))) }) });
    renderInWorkspace(<AnalyticsPage />, { path: "analytics" });

    expect(await screen.findByRole("heading", { name: "AI replies" })).toBeInTheDocument();
    expect(requests[0]?.url.searchParams.get("days")).toBe("30");
    expect(metricValue("Inbound messages")).toBe("60");
    expect(metricValue("Average first response")).toBe("42m");
    expect(metricValue("Handled without a person")).toBe("20%");
    expect(screen.getByText("Average time to resolve").nextElementSibling).toHaveTextContent("—");
    expect(metricValue("Send rate")).toBe("75%");
    expect(metricValue("Win rate")).toBe("—");
    expect(screen.getByRole("heading", { name: "Who handled conversations" })).toBeInTheDocument();
    expect(metricValue("Median time to teammate reply")).toBe("12m");
    expect(metricValue("Open questions")).toBe("2");
    expect(metricValue("Requests shown")).toBe("2");
    const channels = screen.getByRole("heading", { name: "Inbound messages by channel" }).closest("section");
    expect(channels).not.toBeNull();
    if (channels) expect(within(channels).getAllByRole("listitem").map((row) => row.textContent)).toEqual(["Email40 (67%)", "WhatsApp20 (33%)"]);
  });

  it("reloads for the chosen period and explains an empty channel breakdown", async () => {
    const requests = mockApi({ "GET /api/analytics": ({ url }) => ({ body: analytics(Number(url.searchParams.get("days"))) }) });
    const user = userEvent.setup();
    renderInWorkspace(<AnalyticsPage />, { path: "analytics" });
    await screen.findByRole("heading", { name: "Pipeline" });

    await user.click(screen.getByRole("combobox", { name: "Period" }));
    await user.click(screen.getByRole("option", { name: "Last 7 days" }));

    expect(await screen.findByText("No customer messages arrived in this period.")).toBeInTheDocument();
    expect(metricValue("Inbound messages")).toBe("14");
    const requested = requests.map((entry) => entry.url.searchParams.get("days"));
    expect(requested).toContain("7");
  });

  it("reads the period from the URL", async () => {
    const requests = mockApi({ "GET /api/analytics": () => ({ body: analytics(90) }) });
    renderInWorkspace(<AnalyticsPage />, { path: "analytics?days=90" });

    await screen.findByRole("heading", { name: "Pipeline" });
    expect(screen.getByRole("combobox", { name: "Period" })).toHaveTextContent("Last 90 days");
    expect(requests[0]?.url.searchParams.get("days")).toBe("90");
  });

  it("calls out an empty period while keeping live workload distinct", async () => {
    const empty = analytics(30);
    empty.conversations.inbound_messages = 0;
    empty.conversations.inbound_by_channel = {};
    empty.conversations.resolved = 0;
    empty.escalations = { created: 0, missed_slas: 0 };
    empty.drafts = { created: 0, sent: 0, edited: 0, rejected: 0, send_rate_percent: null };
    empty.leads = { created: 0, won: 0, lost: 0, win_rate_percent: null };
    empty.handled_by = { known_answer: 0, agent: 0, teammate: 0, handed_off: 0, no_reply: 0 };
    empty.handoffs = { count: 0, median_reply_minutes: null };
    empty.knowledge_gaps = { open: 0, resolved: 0 };
    empty.outbound = { confirmed: 0, failed: 0, dead: 0 };
    empty.contact_capture = { shown: 0, answered: 0, skipped: 0 };
    empty.follow_up = { completed: 0, missed: 0 };
    empty.channel_health = [];
    mockApi({ "GET /api/analytics": { body: empty } });
    renderInWorkspace(<AnalyticsPage />, { path: "analytics" });

    expect(await screen.findByText("No activity was recorded in this period. Live workload and channel health below reflect the records currently stored.")).toBeInTheDocument();
    expect(metricValue("Active conversations")).toBe("12");
  });
});
