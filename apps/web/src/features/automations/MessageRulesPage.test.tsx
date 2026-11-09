import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { findRequest, mockApi } from "@/test/mockApi";
import { renderRoute, workspaceUrl } from "@/test/render";
import type { GeneratedWorkflow, WorkflowSummary } from "./api";
import { MessageRulesPage } from "./MessageRulesPage";

const ROUTE = "/app/:workspaceId/assistant/rules/:workflowId?";
const members = [
  {
    id: "u1",
    display_name: "Priya",
    email: "priya@example.com",
    role: "agent",
  },
];
const channels = [
  {
    id: "c1",
    channel: "email",
    provider: "imap",
    status: "active",
    name: "Support",
    address: "help@example.com",
    capabilities: {},
    created_at: "2026-01-01T00:00:00Z",
    inbox_status: "connected",
    outbox_status: "connected",
  },
];

const generated: GeneratedWorkflow = {
  name: "Route billing questions",
  description: "Send billing to Priya",
  definition: {
    schema: "inbound.v1",
    trigger: { type: "inbound_message", channels: ["email"] },
    match_mode: "all",
    conditions: [
      {
        key: "condition_1",
        field: "message_body",
        op: "contains",
        value: "billing",
      },
    ],
    actions: [
      { key: "then_action_1", type: "assign_conversation", user_id: "u1" },
    ],
  },
  limitations: ["Replying to the customer is not supported."],
};

const paused: WorkflowSummary = {
  id: "wf1",
  name: "Escalate urgent",
  description: "",
  status: "paused",
  version_id: "v1",
  version: 1,
  definition: generated.definition,
  updated_at: "2026-10-01T10:00:00Z",
};

describe("MessageRulesPage", () => {
  it("drafts a message rule from a description, then saves it and opens it", async () => {
    const user = userEvent.setup();
    const requests = mockApi({
      "GET /api/workflows": { body: { items: [], can_manage: true } },
      "GET /api/members": { body: members },
      "GET /api/channels": { body: channels },
      "POST /api/workflows/generate": ({ body }) =>
        JSON.stringify(body).includes("billing")
          ? { body: generated }
          : { status: 400, body: { error: "bad goal" } },
      "POST /api/workflows": { status: 201, body: { id: "wf9" } },
      "GET /api/workflows/wf9": {
        body: {
          item: { ...paused, ...generated, id: "wf9", status: "draft" },
          can_manage: true,
        },
      },
      "GET /api/workflows/wf9/runs": { body: { items: [] } },
    });
    const router = renderRoute(
      ROUTE,
      workspaceUrl("assistant/rules/new"),
      <MessageRulesPage />,
    );

    await user.type(
      await screen.findByLabelText("What should this message rule do?"),
      "Send billing questions to Priya",
    );
    await user.click(
      screen.getByRole("button", { name: "Draft message rule" }),
    );

    expect(
      await screen.findByDisplayValue("Route billing questions"),
    ).toBeInTheDocument();
    expect(
      screen.getByText("Replying to the customer is not supported."),
    ).toBeInTheDocument();
    expect(screen.getByRole("figure", { name: "Rule map" })).toHaveTextContent(
      "Assign to Priya",
    );

    await user.click(screen.getByRole("button", { name: "Save draft" }));

    await waitFor(() => {
      expect(router.state.location.pathname).toBe(
        workspaceUrl("assistant/rules/wf9"),
      );
    });
    expect(findRequest(requests, "POST", "/api/workflows")?.body).toMatchObject(
      {
        name: "Route billing questions",
        definition: { else_actions: [], conditions: [{ value: "billing" }] },
      },
    );
  });

  it("explains when drafting from a description is not available", async () => {
    const user = userEvent.setup();
    mockApi({
      "GET /api/workflows": { body: { items: [], can_manage: true } },
      "GET /api/members": { body: members },
      "GET /api/channels": { body: channels },
      "POST /api/workflows/generate": {
        status: 503,
        body: { error: "configure OPENAI_API_KEY to generate workflow drafts" },
      },
    });
    renderRoute(
      ROUTE,
      workspaceUrl("assistant/rules/new"),
      <MessageRulesPage />,
    );

    await user.type(
      await screen.findByLabelText("What should this message rule do?"),
      "Escalate refunds",
    );
    await user.click(
      screen.getByRole("button", { name: "Draft message rule" }),
    );

    expect(
      await screen.findByText(/no AI provider configured/),
    ).toBeInTheDocument();
    await user.click(
      screen.getByRole("button", { name: /Escalate urgent messages/ }),
    );
    expect(
      screen.getByDisplayValue("Escalate urgent messages"),
    ).toBeInTheDocument();
  });

  it("confirms that resuming skips messages received while paused", async () => {
    const user = userEvent.setup();
    const requests = mockApi({
      "GET /api/workflows": { body: { items: [paused], can_manage: true } },
      "GET /api/members": { body: members },
      "GET /api/channels": { body: channels },
      "GET /api/workflows/wf1": { body: { item: paused, can_manage: true } },
      "GET /api/workflows/wf1/runs": { body: { items: [] } },
      "POST /api/workflows/wf1/resume": { body: { ok: true } },
    });
    renderRoute(
      ROUTE,
      workspaceUrl("assistant/rules/wf1"),
      <MessageRulesPage />,
    );

    await user.click(await screen.findByRole("button", { name: "Resume" }));
    const dialog = screen.getByRole("alertdialog", {
      name: "Resume this message rule?",
    });
    expect(dialog).toHaveTextContent(
      /Messages received while paused are not processed\./,
    );
    await user.click(within(dialog).getByRole("button", { name: "Resume" }));

    await waitFor(() => {
      expect(
        findRequest(requests, "POST", "/api/workflows/wf1/resume"),
      ).toBeDefined();
    });
    expect(await screen.findByText("Resumed")).toBeInTheDocument();
  });
});
