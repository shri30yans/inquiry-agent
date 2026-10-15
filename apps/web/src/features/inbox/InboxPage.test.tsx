import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { mockApi, type ApiResponse } from "@/test/mockApi";
import { renderRoute, WORKSPACE_ID, workspaceUrl } from "@/test/render";
import type { ConversationDetail, ConversationSummary } from "./api";
import type { EmailReplyTemplate, WhatsAppTemplate } from "@/features/templates/api";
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
  whatsapp_service_window_open: false,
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
const originalCreateObjectURL = Object.getOwnPropertyDescriptor(URL, "createObjectURL");
const originalRevokeObjectURL = Object.getOwnPropertyDescriptor(URL, "revokeObjectURL");
let clickedDownloadFilename = "";
let createObjectURLMock = vi.fn(() => "blob:receipt");
let revokeObjectURLMock = vi.fn();

function renderInbox(
  path: string,
  savedReplies: EmailReplyTemplate[] = [],
  overrides: Partial<ConversationDetail> = {},
  whatsappTemplates: WhatsAppTemplate[] = [],
  attachmentResponse: ApiResponse = { body: { contents: "receipt" } },
) {
  const selectedDetail = { ...detail, ...overrides };
  const selectedSummary = { ...summary, channel: selectedDetail.channel };
  const requests = mockApi({
    "GET /api/conversations": { body: [selectedSummary] },
    "GET /api/conversations/c1": { body: selectedDetail },
    "GET /api/attachments/f1": attachmentResponse,
    "POST /api/conversations/c1/reply": () => replyResponse,
    "GET /api/members": { body: [] },
    "GET /api/saved-views": { body: { items: [], can_share: true } },
    "GET /api/email-reply-templates": { body: savedReplies },
    "GET /api/templates": { body: whatsappTemplates },
  });
  const router = renderRoute(INBOX_ROUTE, workspaceUrl(path), <InboxPage />, { role: "agent" });
  return { router, requestsTo: (apiPath: string) => requests.filter((request) => request.url.pathname === `/api${apiPath}`) };
}

beforeEach(() => {
  replyResponse = { body: { state: "accepted_by_provider" } };
  clickedDownloadFilename = "";
  createObjectURLMock = vi.fn(() => "blob:receipt");
  revokeObjectURLMock = vi.fn();
  Object.defineProperty(URL, "createObjectURL", { configurable: true, writable: true, value: createObjectURLMock });
  Object.defineProperty(URL, "revokeObjectURL", { configurable: true, writable: true, value: revokeObjectURLMock });
  vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(function (this: HTMLAnchorElement) { clickedDownloadFilename = this.download; });
});

afterEach(() => {
  vi.restoreAllMocks();
  if (originalCreateObjectURL) Object.defineProperty(URL, "createObjectURL", originalCreateObjectURL);
  else Reflect.deleteProperty(URL, "createObjectURL");
  if (originalRevokeObjectURL) Object.defineProperty(URL, "revokeObjectURL", originalRevokeObjectURL);
  else Reflect.deleteProperty(URL, "revokeObjectURL");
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

  it("downloads stored attachments through a scoped authenticated API request", async () => {
    const { requestsTo } = renderInbox("inbox/c1");

    await userEvent.click(await screen.findByRole("button", { name: /receipt\.pdf/ }));
    await waitFor(() => {
      expect(createObjectURLMock).toHaveBeenCalledTimes(1);
    });
    const downloadRequest = requestsTo("/attachments/f1")[0];
    expect(downloadRequest?.url.searchParams.get("org")).toBe(WORKSPACE_ID);
    expect(downloadRequest?.url.searchParams.has("access_token")).toBe(false);
    expect(clickedDownloadFilename).toBe("receipt.pdf");
    await waitFor(() => {
      expect(revokeObjectURLMock).toHaveBeenCalledWith("blob:receipt");
    });
  });

  it("shows a concise retryable message when an attachment download fails", async () => {
    renderInbox("inbox/c1", [], {}, [], { status: 502 });

    await userEvent.click(await screen.findByRole("button", { name: /receipt\.pdf/ }));

    expect(await screen.findByRole("alert")).toHaveTextContent("Could not download this file. Try again.");
    expect(screen.getByRole("button", { name: /receipt\.pdf/ })).toBeEnabled();
  });

  it("sends an assistant draft with its id", async () => {
    const { requestsTo } = renderInbox("inbox/c1");
    await userEvent.click(await screen.findByRole("button", { name: "Use draft" }));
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

  it("sends a website operator reply as text only", async () => {
    const { requestsTo } = renderInbox("inbox/c1", [], { channel: "website", subject: "" });
    const message = await screen.findByRole("textbox", { name: "Message" });
    expect(screen.queryByRole("textbox", { name: "Subject" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /attach/i })).not.toBeInTheDocument();
    expect(screen.queryByLabelText("Reply type")).not.toBeInTheDocument();
    await userEvent.type(message, "Thanks for contacting us.");
    await userEvent.click(screen.getByRole("button", { name: "Send reply" }));

    await waitFor(() => { expect(requestsTo("/conversations/c1/reply")).toHaveLength(1); });
    expect(requestsTo("/conversations/c1/reply")[0]?.body).toEqual({
      body: "Thanks for contacting us.",
      client_request_id: expect.stringMatching(/^[0-9a-f-]{36}$/) as unknown,
    });
    expect(await screen.findByText("Reply submitted for visitor")).toBeInTheDocument();
  });

  it("inserts a saved email response into an inbound conversation and sends the edited reply", async () => {
    const { requestsTo } = renderInbox("inbox/c1", [{ id: "hours-1", label: "Opening hours", subject: "Our opening hours", body_text: "We are open from 9 am to 5 pm." }]);

    expect(await screen.findByText("Where is my order?")).toBeInTheDocument();
    await userEvent.selectOptions(await screen.findByRole("combobox", { name: "Saved reply" }), "hours-1");
    const message = screen.getByRole("textbox", { name: "Message" });
    expect(screen.getByRole("textbox", { name: "Subject" })).toHaveValue("Our opening hours");
    expect(message).toHaveValue("We are open from 9 am to 5 pm.");
    await userEvent.clear(message);
    await userEvent.type(message, "We are open weekdays from 9 am to 5 pm.");
    await userEvent.click(screen.getByRole("button", { name: "Send reply" }));

    await waitFor(() => { expect(requestsTo("/conversations/c1/reply")).toHaveLength(1); });
    expect(requestsTo("/conversations/c1/reply")[0]?.body).toMatchObject({
      subject: "Our opening hours",
      body: "We are open weekdays from 9 am to 5 pm.",
      template_id: "",
      client_request_id: expect.stringMatching(/^[0-9a-f-]{36}$/) as unknown,
    });
    expect(await screen.findByText("Reply sent")).toBeInTheDocument();
  });

  it("requires a registered Meta template after the WhatsApp service window closes", async () => {
    const template: WhatsAppTemplate = {
      id: "wa-template-1",
      account_id: "acct",
      account_name: "Support WhatsApp",
      account_address: "+15550003333",
      label: "Continue inquiry",
      provider_template_name: "continue_inquiry",
      language: "en_US",
      body_parameter_count: 0,
    };
    const { requestsTo } = renderInbox(
      "inbox/c1",
      [],
      { channel: "whatsapp", whatsapp_service_window_open: false },
      [template],
    );

    expect(await screen.findByText(/This customer’s 24-hour window has closed/)).toBeInTheDocument();
    expect(screen.queryByRole("textbox", { name: "Message" })).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Template required" })).toBeDisabled();

    await screen.findByRole("option", { name: /Template: Continue inquiry/ });
    await userEvent.selectOptions(screen.getByRole("combobox", { name: "Reply type" }), template.id);
    expect(screen.getByRole("button", { name: "Send template" })).toBeEnabled();
    await userEvent.click(screen.getByRole("button", { name: "Send template" }));

    await waitFor(() => {
      expect(requestsTo("/conversations/c1/reply")).toHaveLength(1);
    });
    expect(requestsTo("/conversations/c1/reply")[0]?.body).toMatchObject({
      body: "",
      template_id: template.id,
      template_parameters: [],
    });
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
