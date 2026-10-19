import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { mockApi } from "@/test/mockApi";
import { renderInWorkspace } from "@/test/render";
import type { EscalationRule } from "./api";
import { EscalationRulesSettings, type RulePolicyUsageState } from "./EscalationRulesSettings";

const rule: EscalationRule = {
  id: "r1",
  name: "Refunds",
  match_text: "refund",
  assignee_user_id: "u1",
  assignee_name: "Cleo",
  priority: 200,
  sla_minutes: 30,
  enabled: true,
};

const members = [{ id: "u1", display_name: "Cleo", email: "cleo@example.com", role: "agent" }];
const noPolicyUsage: RulePolicyUsageState = { status: "ready", byRuleId: {} };

describe("EscalationRulesSettings", () => {
  it("creates a rule from the dialog and refreshes the list", async () => {
    let saved: EscalationRule[] = [];
    let posted: unknown;
    mockApi({
      "GET /api/escalation-rules": () => ({ body: saved }),
      "GET /api/members": () => ({ body: members }),
      "POST /api/escalation-rules": ({ body }) => {
        posted = body;
        saved = [rule];
        return { status: 201, body: { id: "r1" } };
      },
    });
    const user = userEvent.setup();
    renderInWorkspace(<EscalationRulesSettings usage={noPolicyUsage} />);

    await user.click(await screen.findByRole("button", { name: "Add your first rule" }));
    const dialog = screen.getByRole("dialog", { name: "New escalation rule" });
    await user.click(within(dialog).getByRole("button", { name: "Add rule" }));
    expect(within(dialog).getByText("Name the rule.")).toBeInTheDocument();

    await user.type(within(dialog).getByLabelText("Rule name"), "Refunds");
    await user.type(within(dialog).getByLabelText("Message contains"), "refund");
    await user.selectOptions(within(dialog).getByLabelText("Assign to"), await within(dialog).findByRole("option", { name: "Cleo" }));
    await user.clear(within(dialog).getByLabelText("Priority"));
    await user.type(within(dialog).getByLabelText("Priority"), "200");
    await user.clear(within(dialog).getByLabelText("SLA in minutes"));
    await user.type(within(dialog).getByLabelText("SLA in minutes"), "30");
    await user.click(within(dialog).getByRole("button", { name: "Add rule" }));

    expect(posted).toEqual({ name: "Refunds", match_text: "refund", assignee_user_id: "u1", priority: 200, sla_minutes: 30 });
    expect(await screen.findByText("Assigns to Cleo")).toBeInTheDocument();
    expect(screen.getByText("Added rule “Refunds”")).toBeInTheDocument();
  });

  it("shows the server's reason when a rule cannot be saved", async () => {
    mockApi({
      "GET /api/escalation-rules": () => ({ body: [rule] }),
      "GET /api/members": () => ({ body: members }),
      "POST /api/escalation-rules": () => ({ status: 409, body: { error: "an escalation rule already uses that name" } }),
    });
    const user = userEvent.setup();
    renderInWorkspace(<EscalationRulesSettings usage={noPolicyUsage} />);

    await user.click(await screen.findByRole("button", { name: "New rule" }));
    const dialog = screen.getByRole("dialog", { name: "New escalation rule" });
    await user.type(within(dialog).getByLabelText("Rule name"), "Refunds");
    await user.type(within(dialog).getByLabelText("Message contains"), "refund");
    await user.click(within(dialog).getByRole("button", { name: "Add rule" }));

    expect(await within(dialog).findByText("an escalation rule already uses that name")).toBeInTheDocument();
  });

  it("deletes a rule after confirmation", async () => {
    let saved = [rule];
    const requests = mockApi({
      "GET /api/escalation-rules": () => ({ body: saved }),
      "DELETE /api/escalation-rules/r1": () => {
        saved = [];
        return { status: 204 };
      },
    });
    const user = userEvent.setup();
    renderInWorkspace(<EscalationRulesSettings usage={noPolicyUsage} />);

    await user.click(await screen.findByRole("button", { name: "Delete rule Refunds" }));
    await user.click(within(screen.getByRole("alertdialog", { name: "Delete this rule?" })).getByRole("button", { name: "Delete rule" }));

    expect(await screen.findByText("No escalation rules yet")).toBeInTheDocument();
    expect(requests.some((entry) => entry.method === "DELETE")).toBe(true);
  });

  it("is read-only for agents", async () => {
    mockApi({ "GET /api/escalation-rules": () => ({ body: [rule] }) });
    renderInWorkspace(<EscalationRulesSettings usage={noPolicyUsage} />, { role: "agent" });

    expect(await screen.findByText("Refunds")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "New rule" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /Delete rule/ })).not.toBeInTheDocument();
    expect(screen.getByText("Only owners and admins can add or delete rules.")).toBeInTheDocument();
  });
});
