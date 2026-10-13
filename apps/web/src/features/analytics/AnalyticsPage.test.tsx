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
  };
}

function metricValue(label: string): string | null {
  const term = screen.getByText(label, { selector: "dt" });
  return term.nextElementSibling?.textContent ?? null;
}

describe("AnalyticsPage", () => {
  it("shows each metric group for the default 30-day period", async () => {
    const requests = mockApi({ "GET /api/analytics": ({ url }) => ({ body: analytics(Number(url.searchParams.get("days"))) }) });
    renderInWorkspace(<AnalyticsPage />, { path: "analytics" });

    expect(await screen.findByRole("heading", { name: "Assistant reply drafts" })).toBeInTheDocument();
    expect(requests[0]?.url.searchParams.get("days")).toBe("30");
    expect(metricValue("Inbound messages")).toBe("60");
    expect(metricValue("Average first response")).toBe("42m");
    expect(metricValue("Average time to resolve")).toBe("—");
    expect(metricValue("Send rate")).toBe("75%");
    expect(metricValue("Win rate")).toBe("—");
    const channels = screen.getByRole("heading", { name: "Inbound messages by channel" }).closest("section");
    expect(channels).not.toBeNull();
    if (channels) expect(within(channels).getAllByRole("listitem").map((row) => row.textContent)).toEqual(["Email40 (67%)", "WhatsApp20 (33%)"]);
  });

  it("reloads for the chosen period and explains an empty channel breakdown", async () => {
    const requests = mockApi({ "GET /api/analytics": ({ url }) => ({ body: analytics(Number(url.searchParams.get("days"))) }) });
    const user = userEvent.setup();
    renderInWorkspace(<AnalyticsPage />, { path: "analytics" });
    await screen.findByRole("heading", { name: "Pipeline" });

    await user.selectOptions(screen.getByLabelText("Period"), "Last 7 days");

    expect(await screen.findByText("No customer messages arrived in this period.")).toBeInTheDocument();
    expect(metricValue("Inbound messages")).toBe("14");
    const requested = requests.map((entry) => entry.url.searchParams.get("days"));
    expect(requested).toContain("7");
  });

  it("reads the period from the URL", async () => {
    const requests = mockApi({ "GET /api/analytics": () => ({ body: analytics(90) }) });
    renderInWorkspace(<AnalyticsPage />, { path: "analytics?days=90" });

    await screen.findByRole("heading", { name: "Pipeline" });
    expect(screen.getByLabelText("Period")).toHaveValue("90");
    expect(requests[0]?.url.searchParams.get("days")).toBe("90");
  });
});
