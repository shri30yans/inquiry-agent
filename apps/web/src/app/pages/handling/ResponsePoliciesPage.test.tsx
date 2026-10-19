import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { mockApi, findRequest } from "@/test/mockApi";
import { renderRoute } from "@/test/render";
import { ResponsePoliciesPage } from "./ResponsePoliciesPage";
import type { HandlingPolicy } from "@/features/handling/api";

const policy: HandlingPolicy = {
  id: "p1",
  name: "Support",
  response_mode: "safe_auto",
  agent_id: null,
  agent_name: null,
  configured: false,
  handoff_message: "A teammate will follow up.",
  known_answers: [
    {
      name: "Hours",
      phrases: ["When are you open?"],
      reply: "We open at 9 am.",
    },
  ],
  escalation_rule_ids: [],
  is_system_default: false,
  revision: 4,
};
const routes = {
  "GET /api/handling-policies": {
    body: { policies: [policy], configured: false, can_manage: true },
  },
  "GET /api/agents": {
    body: { agents: [], configured: false, can_manage: true },
  },
  "GET /api/channels": { body: [] },
  "GET /api/escalation-rules": { body: [] },
};
describe("ResponsePoliciesPage", () => {
  it("saves exact answers without requiring AI, including the editor revision", async () => {
    const requests = mockApi({
      ...routes,
      "PUT /api/handling-policies/p1": { body: { ...policy, revision: 5 } },
    });
    renderRoute(
      "/app/assistant/policies/:policyId",
      "/app/assistant/policies/p1",
      <ResponsePoliciesPage />,
    );
    expect(
      await screen.findByRole("checkbox", {
        name: "Use AI for messages without a known answer",
      }),
    ).not.toBeChecked();
    expect(screen.queryByLabelText("AI agent")).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Save policy" }));
    await waitFor(() => {
      expect(
        findRequest(requests, "PUT", "/api/handling-policies/p1"),
      ).toBeDefined();
    });
    expect(
      findRequest(requests, "PUT", "/api/handling-policies/p1")?.body,
    ).toEqual({
      name: "Support",
      response_mode: "safe_auto",
      handoff_message: policy.handoff_message,
      agent_id: null,
      known_answers: policy.known_answers,
      escalation_rule_ids: [],
      expected_revision: 4,
    });
  });
  it("blocks AI mode with no provider and shows a useful error", async () => {
    mockApi(routes);
    renderRoute(
      "/app/assistant/policies/:policyId",
      "/app/assistant/policies/p1",
      <ResponsePoliciesPage />,
    );
    await userEvent.click(
      await screen.findByRole("checkbox", {
        name: "Use AI for messages without a known answer",
      }),
    );
    expect(screen.getByRole("button", { name: "Save policy" })).toBeDisabled();
    expect(screen.getByRole("alert")).toHaveTextContent(
      "AI replies are unavailable",
    );
  });
  it("preserves unsaved content when a stale editor is rejected", async () => {
    mockApi({
      ...routes,
      "PUT /api/handling-policies/p1": {
        status: 409,
        body: {
          error:
            "This policy changed while you were editing. Reload it before saving your changes.",
        },
      },
    });
    renderRoute(
      "/app/assistant/policies/:policyId",
      "/app/assistant/policies/p1",
      <ResponsePoliciesPage />,
    );
    await userEvent.type(
      await screen.findByLabelText("Fixed reply for answer 1"),
      " Closed Sundays.",
    );
    await userEvent.click(screen.getByRole("button", { name: "Save policy" }));
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "changed while you were editing",
    );
    expect(screen.getByLabelText("Fixed reply for answer 1")).toHaveValue(
      "We open at 9 am. Closed Sundays.",
    );
  });
});

describe("policy editing continuity", () => {
  it("creates an agent without navigating away or losing policy text", async () => {
    const user = userEvent.setup();
    const agent = {
      id: "agent-new",
      name: "Support AI",
      instructions: "",
      safety_rules: "",
      configured: true,
    };
    const requests = mockApi({
      ...routes,
      "GET /api/handling-policies": {
        body: { policies: [policy], configured: true, can_manage: true },
      },
      "GET /api/agents": () => ({
        body: {
          agents: requests.some((request) => request.method === "POST")
            ? [agent]
            : [],
          configured: true,
          can_manage: true,
        },
      }),
      "POST /api/agents": { status: 201, body: agent },
    });
    const router = renderRoute(
      "/app/assistant/policies/:policyId",
      "/app/assistant/policies/p1",
      <ResponsePoliciesPage />,
    );
    await user.type(
      await screen.findByLabelText("Fixed reply for answer 1"),
      " Closed Sundays.",
    );
    await user.click(
      screen.getByRole("checkbox", {
        name: "Use AI for messages without a known answer",
      }),
    );
    await user.click(
      screen.getByRole("button", { name: "Create an AI agent" }),
    );
    await user.type(await screen.findByLabelText("Agent name"), "Support AI");
    await user.click(screen.getByRole("button", { name: "Create AI agent" }));
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    });
    expect(screen.getByLabelText("Fixed reply for answer 1")).toHaveValue(
      "We open at 9 am. Closed Sundays.",
    );
    expect(screen.getByRole("combobox", { name: /AI agent/ })).toHaveValue("agent-new");
    expect(router.state.location.pathname).toBe("/app/assistant/policies/p1");
  });

  it("uses its own saved revision for the next save", async () => {
    const user = userEvent.setup();
    const requests = mockApi({
      ...routes,
      "PUT /api/handling-policies/p1": { body: { ...policy, revision: 5 } },
    });
    renderRoute(
      "/app/assistant/policies/:policyId",
      "/app/assistant/policies/p1",
      <ResponsePoliciesPage />,
    );
    await user.click(
      await screen.findByRole("button", { name: "Save policy" }),
    );
    await screen.findByText("Response policy saved");
    await user.type(screen.getByLabelText("Policy name"), " v2");
    await user.click(screen.getByRole("button", { name: "Save policy" }));
    await waitFor(() => {
      const saves = requests.filter((request) => request.method === "PUT");
      expect(saves).toHaveLength(2);
      expect(saves[1]?.body).toMatchObject({ expected_revision: 5 });
    });
  });
});
