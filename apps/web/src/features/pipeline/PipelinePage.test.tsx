import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { stubFetch, type RecordedRequest } from "@/test/mockApi";
import { currentUrl, renderRoute, workspaceUrl } from "@/test/render";
import type { Lead } from "./api";
import { PipelinePage } from "./PipelinePage";
import { testLead } from "./testLead";

const MEMBER = { id: "5d0c3a52-6c1f-4c35-9a52-3d1f0e6b8a11", display_name: "Sam Rivera", email: "sam@example.com", role: "agent" };
const CONVERSATION_ID = "1a2b3c4d-1d0e-4b1e-9b8a-6e0c0d1f2a3b";

function api(leads: Lead[]) {
  return stubFetch((call) => ({ body: respond(call, leads) }));
}

function respond(call: RecordedRequest, leads: Lead[]): unknown {
  const path = call.url.pathname;
  if (path === "/api/members") return [MEMBER];
  if (path === "/api/saved-views") return { items: [], can_share: true };
  if (path === "/api/conversations") return [];
  if (path === "/api/leads" && call.method === "GET") {
    const stage = call.url.searchParams.get("stage");
    const items = stage ? leads.filter((lead) => lead.stage === stage) : leads;
    return { items, has_more: false };
  }
  if (path === "/api/leads" && call.method === "POST") return testLead({ id: "new-lead", title: "Annual contract" });
  return testLead();
}

function renderPipeline(url = workspaceUrl("pipeline")) {
  return renderRoute("/app/:workspaceId/pipeline", url, <PipelinePage />, { role: "admin" });
}

describe("PipelinePage", () => {
  it("shows leads by stage and links to the originating conversation", async () => {
    api([testLead(), testLead({ id: "l2", title: "Support plan", stage: "won", conversation_id: CONVERSATION_ID, conversation_subject: "Pricing question" })]);
    renderPipeline();

    const newColumn = await screen.findByRole("region", { name: "New" });
    expect(within(newColumn).getByRole("link", { name: "Website redesign" })).toBeInTheDocument();
    const wonColumn = screen.getByRole("region", { name: "Won" });
    expect(within(wonColumn).getByRole("link", { name: "Pricing question" })).toHaveAttribute("href", workspaceUrl(`inbox/${CONVERSATION_ID}`));
    expect(screen.getByText("$1,250.00", { selector: "dd" })).toBeInTheDocument();
  });

  it("keeps the stage filter in the URL and sends it to the API", async () => {
    const calls = api([testLead(), testLead({ id: "l2", title: "Support plan", stage: "won" })]);
    const router = renderPipeline();
    await screen.findByRole("region", { name: "New" });

    await userEvent.selectOptions(screen.getByLabelText("Stage"), "won");

    await waitFor(() => {
      expect(screen.queryByRole("region", { name: "New" })).not.toBeInTheDocument();
    });
    expect(currentUrl(router)).toBe(workspaceUrl("pipeline?stage=won"));
    expect(calls.some((call) => call.url.pathname === "/api/leads" && call.url.searchParams.get("stage") === "won")).toBe(true);
  });

  it("creates a lead from the dialog after validating it", async () => {
    const calls = api([]);
    const router = renderPipeline();
    await userEvent.click(await screen.findByRole("link", { name: "New lead" }));

    const dialog = await screen.findByRole("dialog", { name: "New lead" });
    await userEvent.click(within(dialog).getByRole("button", { name: "Create lead" }));
    expect(within(dialog).getByText("Add a title for this opportunity.")).toBeInTheDocument();

    await userEvent.type(within(dialog).getByLabelText("Opportunity"), "Annual contract");
    await userEvent.type(within(dialog).getByLabelText("Estimated value"), "4800");
    await userEvent.selectOptions(within(dialog).getByLabelText("Owner"), MEMBER.id);
    await userEvent.click(within(dialog).getByRole("button", { name: "Create lead" }));

    await screen.findByText("Created lead “Annual contract”");
    const post = calls.find((call) => call.method === "POST");
    expect(post?.body).toMatchObject({ title: "Annual contract", value_minor: 480000, currency: "USD", owner_user_id: MEMBER.id, stage: "new" });
    expect(currentUrl(router)).toMatch(/pipeline$/);
  });

  it("asks for a reason before moving a lead to lost", async () => {
    const lead = testLead();
    const calls = api([lead]);
    renderPipeline();
    await screen.findByRole("region", { name: "New" });

    await userEvent.selectOptions(screen.getByLabelText(`Stage for ${lead.title}`), "lost");
    const dialog = await screen.findByRole("dialog", { name: "Mark lead lost" });
    await userEvent.type(within(dialog).getByLabelText("Why was this opportunity lost?"), "Budget cut");
    await userEvent.click(within(dialog).getByRole("button", { name: "Mark lost" }));

    await waitFor(() => {
      expect(calls.find((call) => call.method === "PATCH")?.body).toEqual({ stage: "lost", loss_reason: "Budget cut", expected_updated_at: lead.updated_at });
    });
  });
});
