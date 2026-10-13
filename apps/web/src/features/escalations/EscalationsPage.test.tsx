import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { mockApi } from "@/test/mockApi";
import { renderInWorkspace, WORKSPACE_ID } from "@/test/render";
import type { EscalationQueueItem } from "./api";
import { EscalationsPage } from "./EscalationsPage";

const overdue: EscalationQueueItem = {
  id: "e1",
  conversation_id: "c1",
  channel: "email",
  subject: "Broken order",
  status: "needs_attention",
  contact_name: "Ana Diaz",
  contact_address: "ana@example.com",
  assignee_user_id: null,
  assignee_name: "",
  reason: "Message matched escalation rule: Urgent",
  rule_name: "Urgent",
  created_at: new Date(Date.now() - 3 * 3_600_000).toISOString(),
  sla_due_at: new Date(Date.now() - 3_600_000).toISOString(),
};

const owned: EscalationQueueItem = {
  ...overdue,
  id: "e2",
  conversation_id: "c2",
  contact_name: "Ben Ito",
  assignee_user_id: "u1",
  assignee_name: "Cleo",
  rule_name: "",
  reason: "Customer asked for a manager",
  sla_due_at: null,
};

describe("EscalationsPage", () => {
  it("summarises the active queue and links each row to its conversation", async () => {
    mockApi({ "GET /api/escalations": () => ({ body: [overdue, owned] }) });
    renderInWorkspace(<EscalationsPage />, { path: "escalations" });

    const row = await screen.findByRole("link", { name: /Ana Diaz/ });
    expect(row).toHaveAttribute("href", `/app/${WORKSPACE_ID}/inbox/c1`);
    expect(within(row).getByText(/Overdue by/)).toBeInTheDocument();
    expect(within(screen.getByRole("link", { name: /Ben Ito/ })).getByText("No SLA")).toBeInTheDocument();

    const summary = screen.getByLabelText("Active escalations");
    expect(within(summary).getByText("Overdue SLA").nextSibling).toHaveTextContent("1");
    expect(within(summary).getByText("Unassigned").nextSibling).toHaveTextContent("1");
  });

  it("narrows to unassigned escalations from the filter in the URL", async () => {
    mockApi({ "GET /api/escalations": () => ({ body: [overdue, owned] }) });
    renderInWorkspace(<EscalationsPage />, { path: "escalations" });
    await screen.findByRole("link", { name: /Ben Ito/ });

    await userEvent.click(screen.getByRole("link", { name: "Unassigned" }));

    expect(screen.queryByRole("link", { name: /Ben Ito/ })).not.toBeInTheDocument();
    expect(screen.getByRole("link", { name: /Ana Diaz/ })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Unassigned" })).toHaveAttribute("aria-current", "page");
  });

  it("requests the history view and explains an empty queue", async () => {
    const requests = mockApi({ "GET /api/escalations": () => ({ body: [] }) });
    renderInWorkspace(<EscalationsPage />, { path: "escalations?view=history" });

    expect(await screen.findByText("No escalations yet")).toBeInTheDocument();
    const requested = requests[0]?.url;
    expect(requested?.searchParams.get("view")).toBe("history");
    expect(requested?.searchParams.get("org")).toBe(WORKSPACE_ID);
  });

  it("offers a retry when the queue fails to load", async () => {
    mockApi({ "GET /api/escalations": () => ({ status: 500, body: { error: "database unavailable" } }) });
    renderInWorkspace(<EscalationsPage />, { path: "escalations" });

    expect(await screen.findByText("database unavailable")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Try again" })).toBeInTheDocument();
  });
});
