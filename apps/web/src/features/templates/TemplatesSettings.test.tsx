import { describe, expect, it } from "vitest";
import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { Channel } from "@/features/channels/api";
import { mockApi } from "@/test/mockApi";
import { renderInWorkspace } from "@/test/render";
import type { EmailReplyTemplate, WhatsAppTemplate } from "./api";
import { EmailRepliesSettings } from "./EmailRepliesSettings";
import { WhatsAppTemplatesSettings } from "./WhatsAppTemplatesSettings";

const account: Channel = {
  id: "33333333-3333-4333-8333-333333333333",
  channel: "whatsapp",
  provider: "whatsapp_cloud",
  status: "active",
  name: "Sales",
  address: "+14155552671",
  capabilities: {},
  created_at: "2026-10-01T10:00:00Z",
  inbox_status: "not_connected",
  outbox_status: "not_connected",
  settings: { phone_number_id: "1" },
};

describe("WhatsAppTemplatesSettings", () => {
  it("validates on the client, then saves for the chosen WhatsApp number", async () => {
    let templates: WhatsAppTemplate[] = [];
    const requests = mockApi({
      "GET /api/templates": () => ({ body: templates }),
      "GET /api/channels": () => ({ body: [{ ...account, id: "e", channel: "email", address: "a@b.co" }, account] }),
      "POST /api/templates": ({ body }) => {
        templates = [{ id: "t1", account_name: "Sales", account_address: account.address, ...(body as Omit<WhatsAppTemplate, "id" | "account_name" | "account_address">) }];
        return { status: 201, body: { id: "t1" } };
      },
    });
    renderInWorkspace(<WhatsAppTemplatesSettings />, { path: "settings/whatsapp-templates" });

    await userEvent.click(await screen.findByRole("button", { name: "Add template" }));
    const dialog = screen.getByRole("dialog");
    const select = within(dialog).getByLabelText("WhatsApp number");
    expect(within(select).getAllByRole("option").map((option) => option.textContent)).toEqual(["Sales · +14155552671"]);

    await userEvent.type(within(dialog).getByLabelText("Team label"), "Order update");
    await userEvent.type(within(dialog).getByLabelText("Approved template name"), "Order Update");
    await userEvent.click(within(dialog).getByRole("button", { name: "Save template" }));
    expect(within(dialog).getByText(/lowercase letters, numbers and underscores, up to/)).toBeInTheDocument();
    expect(requests.some((r) => r.method === "POST")).toBe(false);

    await userEvent.clear(within(dialog).getByLabelText("Approved template name"));
    await userEvent.type(within(dialog).getByLabelText("Approved template name"), "order_update");
    await userEvent.click(within(dialog).getByRole("button", { name: "Save template" }));

    expect(await screen.findByText("Template saved")).toBeInTheDocument();
    expect(requests.find((r) => r.method === "POST")?.body).toEqual({
      account_id: account.id,
      label: "Order update",
      provider_template_name: "order_update",
      language: "en_US",
      body_parameter_count: 0,
    });
    expect(await screen.findByText("order_update · en_US · 0 body variables")).toBeInTheDocument();
  });

  it("asks for a WhatsApp number before templates can be added", async () => {
    mockApi({ "GET /api/templates": () => ({ body: [] }), "GET /api/channels": () => ({ body: [] }) });
    renderInWorkspace(<WhatsAppTemplatesSettings />);
    expect(await screen.findByText("Connect a WhatsApp number first")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Go to Channels" })).toBeInTheDocument();
  });
});

describe("EmailRepliesSettings", () => {
  it("deletes a reply only after confirmation", async () => {
    let replies: EmailReplyTemplate[] = [{ id: "r1", label: "Hours", subject: "", body_text: "We open at 9." }];
    const requests = mockApi({
      "GET /api/email-reply-templates": () => ({ body: replies }),
      "DELETE /api/email-reply-templates/r1": () => {
        replies = [];
        return { status: 204 };
      },
    });
    renderInWorkspace(<EmailRepliesSettings />);

    expect(await screen.findByText("No subject")).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Delete Hours" }));
    const dialog = screen.getByRole("dialog");
    await userEvent.click(within(dialog).getByRole("button", { name: "Cancel" }));
    expect(requests.some((r) => r.method === "DELETE")).toBe(false);

    await userEvent.click(screen.getByRole("button", { name: "Delete Hours" }));
    await userEvent.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Delete" }));
    expect(await screen.findByText("Email reply deleted")).toBeInTheDocument();
    expect(await screen.findByText("No saved email replies yet")).toBeInTheDocument();
  });

  it("opens the create dialog from the URL and hides it from agents", async () => {
    mockApi({ "GET /api/email-reply-templates": () => ({ body: [] }) });
    renderInWorkspace(<EmailRepliesSettings />, { path: "settings/email-replies?new", role: "agent" });
    expect(await screen.findByText("No saved email replies yet")).toBeInTheDocument();
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "New email reply" })).not.toBeInTheDocument();
  });
});
