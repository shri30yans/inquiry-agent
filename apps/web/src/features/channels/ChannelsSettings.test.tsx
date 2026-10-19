import { describe, expect, it } from "vitest";
import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { mockApi } from "@/test/mockApi";
import { renderInWorkspace } from "@/test/render";
import type { Channel } from "@/shared/api/channelTypes";
import { ChannelsSettings } from "./ChannelsSettings";
import { emailChannel, websiteChannel, whatsAppChannel } from "./fixtures";

const NEW_ID = "44444444-4444-4444-8444-444444444444";

describe("ChannelsSettings", () => {
  it("shows inbox and outbox health separately and syncs on request", async () => {
    const requests = mockApi({
      "GET /api/channels": () => ({ body: [emailChannel(), whatsAppChannel()] }),
      "POST /api/channels/22222222-2222-4222-8222-222222222222/sync": () => ({ body: { fetched: 2, created: 2, duplicates: 0 } }),
    });
    renderInWorkspace(<ChannelsSettings />, { path: "channels" });

    expect(await screen.findByText("Inbox: Linked")).toBeInTheDocument();
    expect(screen.getByText("Outbox: Not linked")).toBeInTheDocument();
    expect(screen.getByText("Not verified")).toBeInTheDocument();
    expect(screen.getAllByRole("link", { name: "Handling" })[0]).toHaveAttribute("href", "/app/channels/22222222-2222-4222-8222-222222222222/handling");

    await userEvent.click(screen.getByRole("button", { name: "Sync now: Support" }));
    expect(await screen.findByText("Synced 2 new messages")).toBeInTheDocument();
    expect(requests.some((r) => r.method === "POST" && r.url.pathname.endsWith("/sync"))).toBe(true);
  });

  it("hides management from agents but keeps Sync now", async () => {
    mockApi({ "GET /api/channels": () => ({ body: [emailChannel()] }) });
    renderInWorkspace(<ChannelsSettings />, { path: "channels?connect=email", role: "agent" });

    expect(await screen.findByRole("button", { name: "Sync now: Support" })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /Manage/ })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Add website widget" })).not.toBeInTheDocument();
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });

  it("links a new inbox, then keeps editing the same account after a failed outbox check", async () => {
    let channels: Channel[] = [];
    const requests = mockApi({
      "GET /api/channels": () => ({ body: channels }),
      "POST /api/channels": () => {
        channels = [emailChannel({ id: NEW_ID, status: "unverified", inbox_status: "not_connected" })];
        return { status: 201, body: { id: NEW_ID, status: "unverified" } };
      },
      [`POST /api/channels/${NEW_ID}/verify`]: ({ url }) =>
        url.searchParams.get("part") === "inbox"
          ? { body: { status: "connected", part: "inbox" } }
          : { status: 422, body: { error: "email: invalid_credentials: login refused" } },
      [`PATCH /api/channels/${NEW_ID}`]: () => ({ body: { id: NEW_ID, status: "unverified" } }),
    });
    renderInWorkspace(<ChannelsSettings />, { path: "channels" });

    await userEvent.click((await screen.findAllByRole("button", { name: "Connect email" }))[0] as HTMLElement);
    const dialog = await screen.findByRole("dialog");
    await userEvent.type(within(dialog).getByLabelText(/Email address/), "support@example.com");
    const inbox = within(dialog).getByRole("form", { name: "Inbox" });
    await userEvent.click(within(inbox).getByRole("button", { name: "Link inbox" }));
    expect(within(inbox).getByText(/Enter the mail server host name/)).toBeInTheDocument();

    await userEvent.type(within(inbox).getByLabelText(/Incoming mail server/), "imap.example.com");
    await userEvent.type(within(inbox).getByLabelText(/Password/), "app-password");
    await userEvent.click(within(inbox).getByRole("button", { name: "Link inbox" }));
    expect(await screen.findByText("Inbox linked and verified")).toBeInTheDocument();

    const create = requests.find((r) => r.method === "POST" && r.url.pathname === "/api/channels");
    expect(create?.url.searchParams.get("part")).toBe("inbox");
    expect(create?.body).toMatchObject({
      channel: "email",
      address: "support@example.com",
      email_credentials: { inbox: "app-password", outbox: "" },
    });

    const outbox = within(screen.getByRole("dialog")).getByRole("form", { name: "Outbox" });
    await userEvent.type(within(outbox).getByLabelText(/Outgoing mail server/), "smtp.example.com");
    await userEvent.type(within(outbox).getByLabelText(/Password/), "wrong");
    await userEvent.click(within(outbox).getByRole("button", { name: "Link outbox" }));
    expect(await within(outbox).findByText(/rejected the username or password/)).toBeInTheDocument();
    expect(within(outbox).getByText("Server response: login refused")).toBeInTheDocument();

    const patch = requests.find((r) => r.method === "PATCH");
    expect(patch?.url.searchParams.get("part")).toBe("outbox");
    expect(requests.filter((r) => r.method === "POST" && r.url.pathname === "/api/channels")).toHaveLength(1);
    await waitFor(() => { expect(screen.getByRole("dialog")).toBeInTheDocument(); });
  });

  it("keeps the saved token when a WhatsApp token is left blank", async () => {
    const channel = whatsAppChannel();
    const requests = mockApi({
      "GET /api/channels": () => ({ body: [channel] }),
      [`PATCH /api/channels/${channel.id}`]: () => ({ body: { id: channel.id, status: "unverified" } }),
      [`POST /api/channels/${channel.id}/verify`]: () => ({ body: { status: "connected", part: "" } }),
    });
    renderInWorkspace(<ChannelsSettings />, { path: `channels?channel=${channel.id}` });

    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByLabelText(/access token/)).toHaveValue("");
    expect(within(dialog).getByText(/\/webhooks\/whatsapp/)).toBeInTheDocument();
    await userEvent.click(within(dialog).getByRole("button", { name: "Save and verify" }));

    expect(await screen.findByText("WhatsApp connected and verified")).toBeInTheDocument();
    const patch = requests.find((r) => r.method === "PATCH");
    expect(patch?.body).toMatchObject({ channel: "whatsapp", credentials: { whatsapp_access_token: "" }, settings: { phone_number_id: "1234567890" } });
  });

  it("creates a website API channel and shows its public visitor integration details", async () => {
    let channels: Channel[] = [];
    const requests = mockApi({
      "GET /api/channels": () => ({ body: channels }),
      "POST /api/channels": () => {
        channels = [websiteChannel()];
        return { status: 201, body: { id: NEW_ID, status: "active", provider: "website_api" } };
      },
    });
    renderInWorkspace(<ChannelsSettings />, { path: "channels" });

    const addOptions = await screen.findAllByRole("button", { name: /Add website widget|Connect email|Connect WhatsApp/ });
    expect(addOptions.map((button) => button.textContent)).toEqual(["Add website widget", "Connect email", "Connect WhatsApp"]);
    await userEvent.click(await screen.findByRole("button", { name: "Add website widget" }));
    const dialog = await screen.findByRole("dialog");
    await userEvent.type(within(dialog).getByLabelText("Display name"), "Customer support");
    await userEvent.type(within(dialog).getByLabelText("Allowed website origins"), "https://shop.example.com");
    expect(within(dialog).queryByLabelText("Launcher label")).not.toBeInTheDocument();
    await userEvent.click(within(dialog).getByRole("button", { name: "Create website channel" }));

    expect(await within(dialog).findByRole("link", { name: "Install website chat →" })).toHaveAttribute("href", `/app/channels/${NEW_ID}/install`);
    expect(within(dialog).queryByRole("heading", { name: "Build a custom integration" })).not.toBeInTheDocument();
    const create = requests.find((request) => request.method === "POST" && request.url.pathname === "/api/channels");
    expect(create?.body).toEqual({
      channel: "website",
      name: "Customer support",
      settings: {
        allowed_origins: ["https://shop.example.com"],
        widget: { launcher_label: "Chat", title: "Chat with us", greeting: "Hi there! How can we help?", color: "#2563eb", secondary_color: "#0f8278", roundness: "rounded", send_icon: "arrow-up" },
      },
    });
    expect(requests.some((request) => request.method === "POST" && request.url.pathname.endsWith("/verify"))).toBe(false);
  });
});
