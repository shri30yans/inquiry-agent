import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { findRequest, mockApi } from "@/test/mockApi";
import { renderRoute, workspaceUrl } from "@/test/render";
import type { WorkflowRun } from "./api";
import { RunHistory } from "./RunHistory";

const definition: WorkflowRun["definition"] = {
  schema: "inbound.v1",
  trigger: { type: "inbound_message", channels: ["email"] },
  match_mode: "all",
  conditions: [{ key: "condition_1", field: "message_body", op: "contains", value: "refund" }],
  actions: [{ key: "then_action_1", type: "assign_conversation", user_id: "u1" }],
};

function run(overrides: Partial<WorkflowRun>): WorkflowRun {
  return {
    id: "r1",
    version_id: "v1",
    mode: "live",
    status: "completed",
    source_message_id: "m1",
    conversation_id: "c1",
    definition,
    input: { channel: "email", subject: "Help", body: "I want a refund" },
    trace: { branch: "then", conditions: [{ key: "condition_1", field: "message_body", op: "contains", value: "refund", actual: "I want a refund", passed: true }], actions: [{ key: "then_action_1", type: "assign_conversation", status: "succeeded", output: { assignee_user_id: "u1", changed: true } }] },
    error: null,
    started_at: "2026-10-13T10:00:00Z",
    finished_at: "2026-10-13T10:00:01Z",
    retry_of_run_id: null,
    retried_by: "",
    can_retry: false,
    ...overrides,
  };
}

const runs = [
  run({ id: "r3", status: "failed", error: "message rule assignee is not an active workspace member", can_retry: true, trace: { branch: "then", conditions: [], actions: [{ key: "then_action_1", type: "assign_conversation", status: "failed", error: "message rule assignee is not an active workspace member" }], transaction_rolled_back: true } }),
  run({ id: "r2", status: "skipped", input: { channel: "whatsapp", subject: "", body: "hello" }, trace: { branch: "none", conditions: [] } }),
  run({ id: "r1" }),
  run({ id: "r0", status: "failed", error: "Published message rule definition could not be read.", trace: {} }),
];

describe("RunHistory", () => {
  it("shows live runs with their traces and retries an eligible failure once confirmed", async () => {
    const user = userEvent.setup();
    const requests = mockApi({
      "GET /api/members": { body: [{ id: "u1", display_name: "Priya", email: "p@example.com", role: "agent" }] },
      "GET /api/workflows/wf1/runs": { body: { items: runs } },
      "POST /api/workflows/wf1/runs/r3/retry": { body: { id: "r4", status: "completed" } },
    });
    renderRoute("/app/:workspaceId/assistant/rules/:workflowId", workspaceUrl("assistant/rules/wf1"), <RunHistory workflowId="wf1" canRetry />);

    const items = await screen.findAllByRole("listitem");
    expect(screen.getByText("Completed")).toBeInTheDocument();
    expect(screen.getByText("Skipped")).toBeInTheDocument();
    expect(screen.getAllByText("Failed").length).toBeGreaterThan(0);
    expect(screen.getByText(/channel this rule does not watch/)).toBeInTheDocument();
    expect(screen.getByText("No evaluation was recorded for this run.")).toBeInTheDocument();
    expect((await screen.findAllByText("Assign to Priya")).length).toBe(2);
    expect(screen.getByText(/all of its changes were rolled back/)).toBeInTheDocument();

    expect(screen.getAllByRole("button", { name: "Retry" })).toHaveLength(1);
    const failed = items[0];
    if (!failed) throw new Error("expected a run");
    await user.click(within(failed).getByRole("button", { name: "Retry" }));
    await user.click(within(screen.getByRole("alertdialog", { name: "Retry this run?" })).getByRole("button", { name: "Retry" }));

    await waitFor(() => { expect(findRequest(requests, "POST", "/api/workflows/wf1/runs/r3/retry")).toBeDefined(); });
    expect(await screen.findByText("Retry completed")).toBeInTheDocument();
  });
});
