import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { stubFetch } from "@/test/mockApi";
import { currentUrl, renderRoute, workspaceUrl } from "@/test/render";
import { InboxPage } from "./InboxPage";

const rows = [
  { id: "c1", channel: "email", subject: "Late order", status: "open", unread_count: 1, last_message_at: "2026-10-01T10:00:00Z", preview: "Where is my order?", contact_name: "Ada Lovelace", contact_address: "ada@example.com", assignee_user_id: null, assignee_name: "", priority: "urgent", unread: true, reopened: true },
  { id: "c2", channel: "website", subject: "Pricing", status: "open", unread_count: 0, last_message_at: null, preview: "What does it cost?", contact_name: "Grace Hopper", contact_address: "", assignee_user_id: null, assignee_name: "", priority: "normal", unread: false, reopened: false },
];
const detail = {
  id: "c1", account_id: "a1", channel: "email", whatsapp_service_window_open: false, subject: "Late order", status: "open", priority: "urgent", reopened: true, unread_count: 0, human_takeover: false, assignee_user_id: null, assignee_name: "", escalation_reason: "Order delayed", escalation_due_at: null,
  contact: { id: "customer-1", display_name: "Ada Lovelace", company: "Analytical Engines" },
  messages: [{ id: "m1", direction: "inbound", channel: "email", from_name: "Ada Lovelace", from: "ada@example.com", to: [], subject: "Late order", body_text: "Where is my order?", body_html: null, template_name: null, delivery_status: null, reconcile_required: false, attachments: [], sent_at: "2026-10-01T10:00:00Z", ai_generated: false }], drafts: [], activity: [],
};

describe("InboxPage", () => {
  it("keeps keyboard navigation and sends a reply through the conversation API", async () => {
    const calls = stubFetch((call) => {
      const path = call.url.pathname;
      if (path === "/api/conversations" && call.method === "GET") return { body: rows };
      if (path === "/api/conversations/c1" && call.method === "GET") return { body: detail };
      if (path === "/api/conversations/c2" && call.method === "GET") return { body: { ...detail, id: "c2", subject: "Pricing", contact: null, messages: [], drafts: [] } };
      if (path === "/api/saved-views") return { body: { items: [], can_share: false } };
      if (path === "/api/members") return { body: [] };
      if (path === "/api/email-reply-templates") return { body: [] };
      if (path === "/api/contacts" && call.method === "GET") return { body: { items: [], can_manage: true, has_more: false } };
      if (path === "/api/contacts/customer-1" && call.method === "GET") return { body: { id: "customer-1", display_name: "Ada Lovelace", company: "Analytical Engines", notes: "", tags: [], custom_fields: {}, lifecycle_stage: "customer", identities: [], conversations: [], created_at: "2026-10-01T10:00:00Z", updated_at: "2026-10-01T10:00:00Z", can_manage: true } };
      if (path === "/api/contact-field-definitions") return { body: { items: [] } };
      if (path === "/api/contacts/customer-1/timeline") return { body: { items: [] } };
      if (path === "/api/conversations/c1/reply" && call.method === "POST") return { body: { state: "delivered" } };
      if (path === "/api/conversations/c1" && call.method === "PATCH") return { body: { status: "resolved", assignee_user_id: null } };
      return { status: 404, body: { error: `No fixture for ${call.method} ${path}` } };
    });
    const user = userEvent.setup();
    const router = renderRoute("/app/:workspaceId/inbox/:conversationId?", workspaceUrl("inbox"), <InboxPage />);

    await screen.findByRole("link", { name: /Ada Lovelace/ });
    await user.keyboard("j");
    await waitFor(() => { expect(currentUrl(router)).toBe(workspaceUrl("inbox/c1")); });
    const composer = await screen.findByRole("textbox", { name: "Reply to customer" });
    await user.keyboard("r");
    expect(document.activeElement).toBe(composer);
    await user.type(composer, "I will check this now.");
    await user.click(screen.getByRole("button", { name: "Send reply" }));

    await waitFor(() => { expect(calls.find((call) => call.url.pathname === "/api/conversations/c1/reply")?.body).toMatchObject({ body: "I will check this now." }); });
    composer.blur();
    await user.keyboard("e");
    await waitFor(() => { expect(calls.find((call) => call.method === "PATCH")?.body).toEqual({ status: "resolved" }); });
  });
});
