import { describe, expect, it } from "vitest";
import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { mockApi, findRequest } from "@/test/mockApi";
import { renderRoute } from "@/test/render";
import { emailChannel } from "@/features/channels/fixtures";
import { ChannelHandlingSettingsPage } from "./ChannelHandlingSettingsPage";

const first = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa";
const second = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb";
const handoff = "A teammate will follow up.";
const policies = [
  { id: first, name: "Support", response_mode: "draft_only", handoff_message: handoff, agent_id: "agent-1", agent_name: "Support agent", configured: true, known_answers: [], is_system_default: false },
  { id: second, name: "Sales", response_mode: "human", handoff_message: handoff, agent_id: null, agent_name: null, configured: true, known_answers: [], is_system_default: false },
];
function routes() {
  return {
    "GET /api/channels": { body: [emailChannel({ id: "email-1", handling_policy_id: first })] },
    "GET /api/handling-policies": { body: { policies, configured: true, can_manage: true } },
    "PUT /api/channels/email-1/handling-policy": { status: 204 },
  };
}
describe("ChannelHandlingSettingsPage", () => {
  it("selects shared behavior without embedding policy or agent editors", async () => {
    const requests = mockApi(routes());
    renderRoute("/app/channels/:channelId/handling", "/app/channels/email-1/handling", <ChannelHandlingSettingsPage />);
    expect(await screen.findByRole("link", { name: "View response policy →" })).toHaveAttribute("href", `/app/assistant/policies/${first}`);
    expect(screen.queryByLabelText("Guidance")).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Save selection" })).toBeDisabled();
    await userEvent.click(screen.getByRole("combobox", { name: "Response policy" }));
    await userEvent.click(screen.getByRole("option", { name: "Sales" }));
    expect(findRequest(requests, "PUT", "/api/channels/email-1/handling-policy")).toBeUndefined();
    await userEvent.click(screen.getByRole("button", { name: "Save selection" }));
    expect(await screen.findByText("Channel response policy updated")).toBeInTheDocument();
    expect(findRequest(requests, "PUT", "/api/channels/email-1/handling-policy")?.body).toEqual({ policy_id: second });
  });
  it("keeps assignment read-only for teammates", async () => {
    mockApi(routes());
    renderRoute("/app/channels/:channelId/handling", "/app/channels/email-1/handling", <ChannelHandlingSettingsPage />, { role: "agent" });
    expect(await screen.findByLabelText("Response policy")).toBeDisabled();
    expect(screen.queryByRole("button", { name: "Save selection" })).not.toBeInTheDocument();
  });
});
