import { describe, expect, it } from "vitest";
import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { Channel } from "@/shared/api/channelTypes";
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
  handling_policy_id: "policy-1",
  handling_policy_name: "Sales handling",
  handling_response_mode: "human",
  handling_agent_id: null,
  handling_agent_name: null,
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
    const dialog = screen.getByRole("dialog", { name: "Add WhatsApp template" });
    const numberSelect = within(dialog).getByRole("combobox", { name: "WhatsApp number" });
    await userEvent.click(numberSelect);
    expect(await screen.findByRole("option", { name: "Sales · +14155552671" })).toBeInTheDocument();
    await userEvent.click(screen.getByRole("option", { name: "Sales · +14155552671" }));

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

  it("lets a workspace admin edit the saved WhatsApp template details", async () => {
    let templates: WhatsAppTemplate[] = [{
      id: "wa-1", account_id: account.id, account_name: "Sales", account_address: account.address,
      label: "Order update", provider_template_name: "order_update", language: "en_US", body_parameter_count: 1,
    }];
    const requests = mockApi({
      "GET /api/templates": () => ({ body: templates }),
      "GET /api/channels": () => ({ body: [account] }),
      "PUT /api/templates/wa-1": ({ body }) => {
        const current = templates.find((template) => template.id === "wa-1");
        if (!current) throw new Error("template disappeared");
        templates = [{ ...current, ...(body as Omit<WhatsAppTemplate, "id" | "account_name" | "account_address">) }];
        return { body: { id: "wa-1" } };
      },
    });
    renderInWorkspace(<WhatsAppTemplatesSettings />, { path: "settings/whatsapp-templates" });

    await userEvent.click(await screen.findByRole("button", { name: "Edit Order update" }));
    const dialog = screen.getByRole("dialog", { name: "Edit Order update" });
    expect(within(dialog).getByLabelText("Approved template name")).toHaveValue("order_update");
    expect(within(dialog).getByLabelText("Body variables")).toHaveValue(1);
    await userEvent.clear(within(dialog).getByLabelText("Team label"));
    await userEvent.type(within(dialog).getByLabelText("Team label"), "Order status");
    await userEvent.clear(within(dialog).getByLabelText("Body variables"));
    await userEvent.type(within(dialog).getByLabelText("Body variables"), "2");
    await userEvent.click(within(dialog).getByRole("button", { name: "Save changes" }));

    expect(await screen.findByText("Template updated")).toBeInTheDocument();
    expect(requests.find((request) => request.method === "PUT")?.body).toEqual({
      account_id: account.id, label: "Order status", provider_template_name: "order_update", language: "en_US", body_parameter_count: 2,
    });
    expect(await screen.findByText("Order status")).toBeInTheDocument();
    expect(screen.queryByText("Order update", { selector: "strong" })).not.toBeInTheDocument();
  });

  it("does not offer WhatsApp template editing to agents", async () => {
    mockApi({
      "GET /api/templates": () => ({ body: [{ id: "wa-1", account_id: account.id, account_name: "Sales", account_address: account.address, label: "Order update", provider_template_name: "order_update", language: "en_US", body_parameter_count: 0 }] }),
      "GET /api/channels": () => ({ body: [account] }),
    });
    renderInWorkspace(<WhatsAppTemplatesSettings />, { role: "agent" });
    expect(await screen.findByText("Order update")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Edit Order update" })).not.toBeInTheDocument();
  });
});

describe("EmailRepliesSettings", () => {
  it("lets an owner save a reusable email response", async () => {
    let replies: EmailReplyTemplate[] = [];
    const requests = mockApi({
      "GET /api/email-reply-templates": () => ({ body: replies }),
      "POST /api/email-reply-templates": ({ body }) => {
        replies = [{ id: "hours-1", ...(body as Omit<EmailReplyTemplate, "id">) }];
        return { status: 201, body: { id: "hours-1" } };
      },
    });
    renderInWorkspace(<EmailRepliesSettings />, { path: "settings/email-replies" });

    await userEvent.click(await screen.findByRole("button", { name: "New email reply" }));
    const dialog = screen.getByRole("dialog", { name: "New email reply" });
    await userEvent.type(within(dialog).getByLabelText("Name"), "Opening hours");
    await userEvent.type(within(dialog).getByLabelText("Subject"), "Our opening hours");
    await userEvent.type(within(dialog).getByLabelText("Reply text"), "We are open from 9 am to 5 pm.");
    await userEvent.click(within(dialog).getByRole("button", { name: "Save reply" }));

    expect(await screen.findByText("Email reply saved")).toBeInTheDocument();
    expect(requests.find((request) => request.method === "POST")?.body).toEqual({ label: "Opening hours", subject: "Our opening hours", body_text: "We are open from 9 am to 5 pm." });
    expect(await screen.findByText("Opening hours")).toBeInTheDocument();
  });

  it("lets an owner edit a saved email response", async () => {
    let replies: EmailReplyTemplate[] = [{ id: "hours-1", label: "Opening hours", subject: "Our hours", body_text: "We open at 9." }];
    const requests = mockApi({
      "GET /api/email-reply-templates": () => ({ body: replies }),
      "PUT /api/email-reply-templates/hours-1": ({ body }) => {
        replies = [{ id: "hours-1", ...(body as Omit<EmailReplyTemplate, "id">) }];
        return { body: { ok: true } };
      },
    });
    renderInWorkspace(<EmailRepliesSettings />, { path: "settings/email-replies" });

    await userEvent.click(await screen.findByRole("button", { name: "Edit Opening hours" }));
    const dialog = screen.getByRole("dialog", { name: "Edit email reply" });
    expect(within(dialog).getByLabelText("Subject")).toHaveValue("Our hours");
    expect(within(dialog).getByLabelText("Reply text")).toHaveValue("We open at 9.");
    await userEvent.clear(within(dialog).getByLabelText("Name"));
    await userEvent.type(within(dialog).getByLabelText("Name"), "Business hours");
    await userEvent.clear(within(dialog).getByLabelText("Subject"));
    await userEvent.type(within(dialog).getByLabelText("Subject"), "Our business hours");
    await userEvent.clear(within(dialog).getByLabelText("Reply text"));
    await userEvent.type(within(dialog).getByLabelText("Reply text"), "We open at 8.");
    await userEvent.click(within(dialog).getByRole("button", { name: "Save changes" }));

    expect(await screen.findByText("Email reply updated")).toBeInTheDocument();
    expect(requests.find((request) => request.method === "PUT")?.body).toEqual({ label: "Business hours", subject: "Our business hours", body_text: "We open at 8." });
    expect(await screen.findByText("Business hours")).toBeInTheDocument();
    expect(screen.queryByText("Opening hours")).not.toBeInTheDocument();
  });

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
    const dialog = screen.getByRole("alertdialog", { name: "Delete email reply?" });
    await userEvent.click(within(dialog).getByRole("button", { name: "Cancel" }));
    expect(requests.some((r) => r.method === "DELETE")).toBe(false);

    await userEvent.click(screen.getByRole("button", { name: "Delete Hours" }));
    await userEvent.click(within(screen.getByRole("alertdialog", { name: "Delete email reply?" })).getByRole("button", { name: "Delete" }));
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

  it("does not offer editing to agents", async () => {
    mockApi({
      "GET /api/email-reply-templates": () => ({ body: [{ id: "hours-1", label: "Opening hours", subject: "", body_text: "We open at 9." }] }),
    });
    renderInWorkspace(<EmailRepliesSettings />, { role: "agent" });
    expect(await screen.findByText("Opening hours")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Edit Opening hours" })).not.toBeInTheDocument();
  });
});
