import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { findRequest, mockApi } from "@/test/mockApi";
import { renderRoute, workspaceUrl } from "@/test/render";
import { knowledgeItem } from "./fixtures";
import { KnowledgePage } from "./KnowledgePage";

const ROUTE = "/app/:workspaceId/knowledge";
const published = knowledgeItem({ id: "k1", title: "Delivery time" });
const draft = knowledgeItem({ id: "k2", series_id: "s1", version: 2, supersedes_id: "k1", status: "draft", title: "Delivery time (holidays)", approved_at: null, approved_by: null });
const policy = knowledgeItem({ id: "k3", series_id: "s3", title: "Refunds", kind: "policy", tags: ["refunds"] });

describe("KnowledgePage", () => {
  it("filters from the URL and searches as you type", async () => {
    const user = userEvent.setup();
    mockApi({ "GET /api/knowledge": { body: { items: [draft, published, policy], can_manage: false } } });
    const router = renderRoute(ROUTE, workspaceUrl("knowledge?status=published"), <KnowledgePage />);

    expect(await screen.findByRole("heading", { name: "Refunds" })).toBeInTheDocument();
    expect(screen.queryByRole("heading", { name: "Delivery time (holidays)" })).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: /Published/ })).toHaveAttribute("aria-pressed", "true");
    expect(screen.queryByRole("button", { name: "Add knowledge" })).not.toBeInTheDocument();

    await user.type(screen.getByRole("searchbox", { name: "Search" }), "refund");
    expect(screen.queryByRole("heading", { name: "Delivery time" })).not.toBeInTheDocument();
    expect(router.state.location.search).toBe("?status=published&q=refund");
  });

  it("publishes a draft after saying which version it replaces", async () => {
    const user = userEvent.setup();
    const requests = mockApi({
      "GET /api/knowledge": { body: { items: [draft, published], can_manage: true } },
      "POST /api/knowledge/k2/publish": { body: { ...draft, status: "published" } },
    });
    renderRoute(ROUTE, workspaceUrl("knowledge"), <KnowledgePage />);

    await user.click(await screen.findByRole("button", { name: "Publish" }));
    const dialog = screen.getByRole("dialog");
    expect(dialog).toHaveTextContent("It replaces published version v1");
    await user.click(within(dialog).getByRole("button", { name: "Publish" }));

    await waitFor(() => { expect(findRequest(requests, "POST", "/api/knowledge/k2/publish")).toBeDefined(); });
    expect(await screen.findByText("Published", { selector: "div" })).toBeInTheDocument();
  });

  it("validates and creates a draft", async () => {
    const user = userEvent.setup();
    const requests = mockApi({
      "GET /api/knowledge": { body: { items: [], can_manage: true } },
      "POST /api/knowledge": ({ body }) => ({ status: 201, body: { ...knowledgeItem({ status: "draft" }), ...(body as object) } }),
    });
    renderRoute(ROUTE, workspaceUrl("knowledge"), <KnowledgePage />);

    await user.click(await screen.findByRole("button", { name: "Add your first fact" }));
    const dialog = screen.getByRole("dialog", { name: "New knowledge" });
    await user.click(within(dialog).getByRole("button", { name: "Save as draft" }));
    expect(within(dialog).getByText("Give the fact a title.")).toBeInTheDocument();

    await user.type(within(dialog).getByLabelText("Title"), "Opening hours");
    await user.type(within(dialog).getByLabelText("Approved answer or fact"), "Mon to Fri, 9 to 5.");
    await user.type(within(dialog).getByLabelText("Tags"), "hours, Hours, office");
    await user.click(within(dialog).getByRole("button", { name: "Save as draft" }));

    await waitFor(() => { expect(screen.getByText("Draft created")).toBeInTheDocument(); });
    expect(findRequest(requests, "POST", "/api/knowledge")?.body).toEqual({ kind: "faq", title: "Opening hours", body: "Mon to Fri, 9 to 5.", tags: ["hours", "office"], source_label: "", source_url: "", expires_at: null });
  });
});
