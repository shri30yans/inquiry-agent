import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { stubFetch } from "@/test/mockApi";
import { renderRoute, workspaceUrl } from "@/test/render";
import { PipelinePage } from "./PipelinePage";
import { testLead } from "./testLead";

describe("PipelinePage", () => {
  it("shows leads on the board and switches to the list", async () => {
    stubFetch((call) => {
      if (call.url.pathname === "/api/leads") return { body: { items: [testLead({ title: "Website redesign" })], has_more: false } };
      if (call.url.pathname === "/api/members") return { body: [] };
      if (call.url.pathname === "/api/saved-views") return { body: { items: [], can_share: false } };
      return { status: 404, body: { error: "not found" } };
    });
    renderRoute("/app/*", workspaceUrl("people/leads"), <PipelinePage />);

    expect(await screen.findByRole("heading", { name: "New" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Website redesign" })).toBeInTheDocument();
    await userEvent.click(screen.getByRole("tab", { name: "List view" }));
    expect(await screen.findByRole("columnheader", { name: "Lead" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Website redesign" })).toBeInTheDocument();
  });
});
