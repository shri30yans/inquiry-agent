import { describe, expect, it } from "vitest";
import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { mockApi } from "@/test/mockApi";
import { renderRoute } from "@/test/render";
import { WebsiteWidgetSettingsPage } from "./WebsiteWidgetSettingsPage";
import { websiteChannel } from "./fixtures";

const CHANNEL_ID = "44444444-4444-4444-8444-444444444444";

describe("WebsiteWidgetSettingsPage", () => {
  it("edits and saves appearance settings through the website channel API", async () => {
    const channel = websiteChannel({
      settings: {
        allowed_origins: ["https://shop.example.com"],
        widget: { launcher_label: "Chat", title: "Chat with us", greeting: "Hi there! How can we help?", color: "#2563eb", secondary_color: "#0f8278", roundness: "rounded", send_icon: "arrow-up" },
      },
    });
    const requests = mockApi({
      "GET /api/channels": () => ({ body: [channel] }),
      [`PATCH /api/channels/${CHANNEL_ID}`]: () => ({ body: { id: CHANNEL_ID, status: "active" } }),
    });
    renderRoute(`/app/channels/:channelId/widget`, `/app/channels/${CHANNEL_ID}/widget`, <WebsiteWidgetSettingsPage />);

    const user = userEvent.setup();
    await screen.findByRole("heading", { name: "Customize your website chat" });
    await user.clear(screen.getByLabelText("Chat title"));
    await user.type(screen.getByLabelText("Chat title"), "Acme support");
    expect(screen.getByText("Acme support")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Primary color: Indigo #4f46e5" }));
    await user.click(screen.getByRole("button", { name: "Secondary color: Amber #d97706" }));
    await user.click(screen.getByRole("combobox", { name: "Corner style" }));
    await user.click(screen.getByRole("option", { name: "Soft corners" }));
    await user.click(screen.getByRole("button", { name: "Paper plane" }));
    await user.click(screen.getByRole("button", { name: "Save widget appearance" }));

    expect(await screen.findByText("Widget appearance saved")).toBeInTheDocument();
    const patch = requests.find((request) => request.method === "PATCH");
    expect(patch?.body).toMatchObject({
      channel: "website",
      name: "Customer support",
      settings: {
        allowed_origins: ["https://shop.example.com"],
        widget: {
          launcher_label: "Chat",
          title: "Acme support",
          greeting: "Hi there! How can we help?",
          color: "#4f46e5",
          secondary_color: "#d97706",
          roundness: "soft",
          send_icon: "paper-plane",
        },
      },
    });
  });
});
