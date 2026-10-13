import { describe, expect, it } from "vitest";
import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { mockApi } from "@/test/mockApi";
import { renderInWorkspace } from "@/test/render";
import { AssistantSettings } from "./AssistantSettings";

describe("AssistantSettings", () => {
  it("saves drafting and guidance and keeps the admin's permission", async () => {
    const requests = mockApi({
      "GET /api/assistant": () => ({ body: { enabled: false, instructions: "", mode: "draft_only", configured: true, can_manage: true } }),
      "POST /api/assistant": ({ body }) => ({ body: { ...(body as object), mode: "draft_only", configured: true } }),
    });
    renderInWorkspace(<AssistantSettings />);

    expect(screen.getByText(/never sends anything/)).toBeInTheDocument();
    const toggle = await screen.findByRole("checkbox", { name: /Draft replies/ });
    const save = screen.getByRole("button", { name: "Save settings" });
    expect(save).toBeDisabled();

    await userEvent.click(toggle);
    await userEvent.type(screen.getByLabelText(/Guidance/), "We sell bikes.");
    await userEvent.click(save);

    expect(await screen.findByText("Assistant settings saved")).toBeInTheDocument();
    expect(requests.find((r) => r.method === "POST")?.body).toEqual({ enabled: true, instructions: "We sell bikes." });
    expect(screen.getByRole("button", { name: "Save settings" })).toBeInTheDocument();
  });

  it("is read-only without permission and explains a missing key", async () => {
    mockApi({
      "GET /api/assistant": () => ({ body: { enabled: false, instructions: "Be kind", mode: "draft_only", configured: false, can_manage: false } }),
    });
    renderInWorkspace(<AssistantSettings />, { role: "agent" });

    expect(await screen.findByText(/OPENAI_API_KEY/)).toBeInTheDocument();
    expect(screen.getByRole("checkbox", { name: /Draft replies/ })).toBeDisabled();
    expect(screen.getByLabelText(/Guidance/)).toHaveAttribute("readonly");
    expect(screen.queryByRole("button", { name: "Save settings" })).not.toBeInTheDocument();
  });
});
