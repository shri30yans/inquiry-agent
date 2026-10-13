import { beforeEach, describe, expect, it } from "vitest";
import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { mockApi, type ApiResponse } from "@/test/mockApi";
import { renderRoute, WORKSPACE_ID, workspaceUrl } from "@/test/render";
import type { ConversationDetail, ConversationSummary } from "./api";
import { InboxPage } from "./InboxPage";

const summary: ConversationSummary = {
  id: "c1",
  channel: "email",
  subject: "Late order",
  status: "open",
  unread_count: 2,
  last_message_at: "2026-10-01T10:00:00Z",
  preview: "Where is my order?",
  contact_name: "Ada Lovelace",
  contact_address: "ada@example.com",
  assignee_user_id: null,
  assignee_name: "",
};

const detail: ConversationDetail = {
  id: "c1",
  account_id: "acct",
  channel: "email",
  subject: "Late order",
  status: "open",
  unread_count: 0,
  human_takeover: false,
  assignee_user_id: null,
  assignee_name: "",
  escalation_reason: "",
  escalation_due_at: null,
  contact: { id: "contact-1", display_name: "Ada Lovelace", company: "Analytical Engines" },
  messages: [
    {
      id: "m1",
      direction: "inbound",
      channel: "email",
      from_name: "Ada Lovelace",
      from: "ada@example.com",
      to: ["support@shop.test"],
      subject: "Late order",
      body_text: "Where is my order?",
      body_html: null,
      template_name: null,
      delivery_status: null,
      reconcile_required: false,
      attachments: [{ id: "f1", filename: "receipt.pdf", content_type: "application/pdf", size_bytes: 2048, inline: false, status: "stored" }],
      sent_at: "2026-10-01T10:00:00Z",
      ai_generated: false,
    },
  ],
  drafts: [
    {
      id: "d1",
      body_text: "Your order ships tomorrow.",
      category: "Shipping",
      confidence: 0.9,
      rationale: "",
      unanswered_questions: null,
      knowledge_context: null,
      created_at: "2026-10-01T10:01:00Z",
    },
  ],
};

const INBOX_ROUTE = "/app/:workspaceId/inbox/:conversationId?";

let replyResponse: ApiResponse;

function renderInbox(path: string) {
  const requests = mockApi({
    "GET /api/conversations": { body: [summary] },
    "GET /api/conversations/c1": { body: detail },
    "POST /api/conversations/c1/reply": () => replyResponse,
    "GET /api/members": { body: [] },
    "GET /api/saved-views": { body: { items: [], can_share: true } },
    "GET /api/email-reply-templates": { body: [] },
    "GET /api/templates": { body: [] },
  });
  const router = renderRoute(INBOX_ROUTE, workspaceUrl(path), <InboxPage />, { role: "agent" });
  return { router, requestsTo: (apiPath: string) => requests.filter((request) => request.url.pathname === `/api${apiPath}`) };
}

beforeEach(() => {
  replyResponse = { body: { state: "accepted_by_provider" } };
});

describe("InboxPage", () => {
  it("lists conversations and invites the user to pick one", async () => {
    renderInbox("inbox");

    expect(await screen.findByRole("link", { name: /Ada Lovelace/ })).toHaveAttribute("href", workspaceUrl("inbox/c1"));
    expect(screen.getByRole("heading", { name: "Select a conversation" })).toBeInTheDocument();
  });

  it("keeps the status filter in the URL and sends it to the API", async () => {
    const { router, requestsTo } = renderInbox("inbox");
    await screen.findByRole("link", { name: /Ada Lovelace/ });

    await userEvent.click(screen.getByRole("button", { name: "Needs attention" }));

    expect(router.state.location.search).toBe("?status=needs_attention");
    await waitFor(() => {
      expect(requestsTo("/conversations").some(({ url }) => url.searchParams.get("status") === "needs_attention")).toBe(true);
    });
    expect(screen.getByRole("button", { name: "Needs attention" })).toHaveAttribute("aria-pressed", "true");
  });

  it("focuses search with Ctrl+K", async () => {
    renderInbox("inbox");
    await screen.findByRole("link", { name: /Ada Lovelace/ });

    await userEvent.keyboard("{Control>}k{/Control}");

    expect(screen.getByRole("searchbox", { name: "Search conversations" })).toHaveFocus();
  });

  it("sends an assistant draft with its id and links attachments for download", async () => {
    const { requestsTo } = renderInbox("inbox/c1");

    expect(await screen.findByRole("link", { name: /receipt\.pdf/ })).toHaveAttribute("href", `/api/attachments/f1?org=${WORKSPACE_ID}`);
    await userEvent.click(screen.getByRole("button", { name: "Use draft" }));
    const message = screen.getByRole("textbox", { name: "Message" });
    expect(message).toHaveValue("Your order ships tomorrow.");
    expect(message).toHaveFocus();

    await userEvent.click(screen.getByRole("button", { name: "Send reply" }));

    await waitFor(() => {
      expect(requestsTo("/conversations/c1/reply")).toHaveLength(1);
    });
    expect(requestsTo("/conversations/c1/reply")[0]?.body).toMatchObject({
      body: "Your order ships tomorrow.",
      draft_id: "d1",
      attachment_ids: [],
      client_request_id: expect.stringMatching(/^[0-9a-f-]{36}$/) as unknown,
    });
    expect(await screen.findByText("Reply sent")).toBeInTheDocument();
  });

  it("shows the linked contact and links to their profile", async () => {
    renderInbox("inbox/c1");

    expect(await screen.findByRole("link", { name: "View contact" })).toHaveAttribute("href", workspaceUrl("contacts/contact-1"));
    expect(screen.getByText("Analytical Engines")).toBeInTheDocument();
  });

  it("warns instead of confirming when delivery is unknown", async () => {
    replyResponse = { status: 202, body: { state: "unknown", warning: "delivery state is unknown; reconcile before retrying" } };
    renderInbox("inbox/c1");

    await userEvent.type(await screen.findByRole("textbox", { name: "Message" }), "On its way");
    await userEvent.click(screen.getByRole("button", { name: "Send reply" }));

    const alert = await screen.findByText("We could not confirm this reply was delivered");
    expect(within(alert.closest("[role=alert]") ?? document.body).getByText(/Do not send it again yet/)).toBeInTheDocument();
    expect(screen.queryByText("Reply sent")).not.toBeInTheDocument();
  });

  it("explains what is missing instead of sending an empty reply", async () => {
    const { requestsTo } = renderInbox("inbox/c1");
    await screen.findByRole("textbox", { name: "Message" });

    await userEvent.click(screen.getByRole("button", { name: "Send reply" }));

    expect(screen.getByText("Write a reply before sending.")).toBeInTheDocument();
    expect(requestsTo("/conversations/c1/reply")).toHaveLength(0);
  });
});
