import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { findRequest, mockApi } from "@/test/mockApi";
import { renderRoute, workspaceUrl } from "@/test/render";
import { knowledgeItem } from "./fixtures";
import { KnowledgePage } from "./KnowledgePage";

const ROUTE = "/app/:workspaceId/assistant/knowledge";
const published = knowledgeItem({ id: "k1", title: "Delivery time" });
const draft = knowledgeItem({ id: "k2", series_id: "s1", version: 2, supersedes_id: "k1", status: "draft", title: "Delivery time (holidays)", approved_at: null, approved_by: null });
const policy = knowledgeItem({ id: "k3", series_id: "s3", title: "Refunds", kind: "policy", tags: ["refunds"] });

describe("KnowledgePage", () => {
  it("filters from the URL and searches as you type", async () => {
    const user = userEvent.setup();
    mockApi({ "GET /api/knowledge": { body: { items: [draft, published, policy], can_manage: false } }, "GET /api/knowledge/unanswered": { body: { items: [] } } });
    const router = renderRoute(ROUTE, workspaceUrl("assistant/knowledge?status=published"), <KnowledgePage />);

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
    let items = [draft, published];
    const requests = mockApi({
      "GET /api/knowledge": () => ({ body: { items, can_manage: true } }),
      "GET /api/knowledge/unanswered": { body: { items: [] } },
      "POST /api/knowledge/k2/publish": () => {
        items = [{ ...draft, status: "published" }, published];
        return { body: { ...draft, status: "published" } };
      },
    });
    renderRoute(ROUTE, workspaceUrl("assistant/knowledge"), <KnowledgePage />);

    await user.click(await screen.findByRole("button", { name: "Publish" }));
    const dialog = screen.getByRole("alertdialog");
    expect(dialog).toHaveTextContent("It replaces published version v1");
    await user.click(within(dialog).getByRole("button", { name: "Publish" }));

    await waitFor(() => { expect(findRequest(requests, "POST", "/api/knowledge/k2/publish")).toBeDefined(); });
    const publishedCard = (await screen.findByRole("heading", { name: draft.title })).closest("li");
    expect(publishedCard).not.toBeNull();
    if (!publishedCard) return;
    expect(within(publishedCard).getByText("Published")).toBeInTheDocument();
  });

  it("validates and creates a draft", async () => {
    const user = userEvent.setup();
    const requests = mockApi({
      "GET /api/knowledge": { body: { items: [], can_manage: true } },
      "GET /api/knowledge/unanswered": { body: { items: [] } },
      "POST /api/knowledge": ({ body }) => ({ status: 201, body: { ...knowledgeItem({ status: "draft" }), ...(body as object) } }),
    });
    renderRoute(ROUTE, workspaceUrl("assistant/knowledge"), <KnowledgePage />);

    await user.click(await screen.findByRole("button", { name: "Add your first fact" }));
    const dialog = screen.getByRole("dialog", { name: "New knowledge" });
    await user.click(within(dialog).getByRole("button", { name: "Save as draft" }));
    expect(within(dialog).getByText("Give the fact a title.")).toBeInTheDocument();

    await user.type(within(dialog).getByLabelText("Title"), "Opening hours");
    await user.type(within(dialog).getByLabelText("Approved answer or fact"), "Mon to Fri, 9 to 5.");
    await user.type(within(dialog).getByLabelText("Tags"), "hours, Hours, office");
    await user.click(within(dialog).getByRole("button", { name: "Save as draft" }));

    await waitFor(() => { expect(screen.getByText("Draft created")).toBeInTheDocument(); });
    expect(findRequest(requests, "POST", "/api/knowledge")?.body).toEqual({ kind: "faq", title: "Opening hours", body: "Mon to Fri, 9 to 5.", tags: ["hours", "office"], source_label: "", source_url: "", expires_at: null, review_by: null });
  });

  it("turns an unanswered question into a draft through the real resolve endpoint", async () => {
    const user = userEvent.setup();
    const question = { id: "q1", conversation_id: "c1", text: "Do you deliver on Sundays?", repeats: 3, created_at: "2026-10-17T00:00:00Z" };
    const requests = mockApi({
      "GET /api/knowledge": { body: { items: [], can_manage: true } },
      "GET /api/knowledge/unanswered": { body: { items: [question] } },
      "POST /api/knowledge/unanswered/q1/resolve": ({ body }) => ({ status: 201, body: knowledgeItem({ title: question.text, body: (body as { answer: string }).answer, status: "draft" }) }),
    });
    renderRoute(ROUTE, workspaceUrl("assistant/knowledge"), <KnowledgePage />);

    await user.click(await screen.findByText("Add an answer"));
    await user.type(screen.getByRole("textbox", { name: "Verified answer" }), "Sunday deliveries are unavailable.");
    await user.click(screen.getByRole("button", { name: "Save as draft" }));
    await waitFor(() => { expect(findRequest(requests, "POST", "/api/knowledge/unanswered/q1/resolve")?.body).toEqual({ answer: "Sunday deliveries are unavailable." }); });
  });

  it("does not offer answer or dismiss actions to members without manage access", async () => {
    mockApi({
      "GET /api/knowledge": { body: { items: [], can_manage: false } },
      "GET /api/knowledge/unanswered": { body: { items: [{ id: "q1", conversation_id: "c1", text: "Do you deliver on Sundays?", repeats: 1, created_at: "2026-10-17T00:00:00Z" }] } },
    });
    renderRoute(ROUTE, workspaceUrl("assistant/knowledge"), <KnowledgePage />);
    expect(await screen.findByText("Do you deliver on Sundays?")).toBeInTheDocument();
    expect(screen.queryByText("Add an answer")).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Dismiss" })).not.toBeInTheDocument();
  });
});
