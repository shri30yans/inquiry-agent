import { describe, expect, it, vi } from "vitest";
import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { mockApi } from "@/test/mockApi";
import { renderRoute } from "@/test/render";
import { websiteChannel } from "./fixtures";
import { WebsiteInstallationPage } from "./WebsiteInstallationPage";

const route = "/app/channels/:channelId/install";
describe("WebsiteInstallationPage", () => {
  it("shows a channel-specific widget snippet and copies it", async () => {
    const user = userEvent.setup();
    const writeText = vi
      .spyOn(navigator.clipboard, "writeText")
      .mockResolvedValue();
    mockApi({
      "GET /api/channels": { body: [websiteChannel({ id: "site-1" })] },
      "GET /api/channels/site-1/website-diagnostics": { body: { last_seen_origin: "https://shop.example.com", last_seen_at: "2026-10-16T10:00:00Z", origin_rejections: 2 } },
    });
    renderRoute(
      route,
      "/app/channels/site-1/install",
      <WebsiteInstallationPage />,
    );
    const label = await screen.findByText("Widget embed");
    const example = label.closest("div")?.parentElement;
    expect(example).toHaveTextContent('data-channel-id="site-1"');
    expect(example).toHaveTextContent("/public/widget/v1.js");
    await user.click(
      within(example as HTMLElement).getByRole("button", { name: "Copy" }),
    );
    expect(writeText).toHaveBeenCalledWith(
      expect.stringContaining('data-channel-id="site-1"'),
    );
    expect(
      within(example as HTMLElement).getByRole("button", { name: "Copied" }),
    ).toBeInTheDocument();
    expect(screen.getByText("1. Create a visitor session")).toBeInTheDocument();
    expect(screen.getByText("4. End the visitor session")).toBeInTheDocument();
    expect(await screen.findByText(/Last seen from origin https:\/\/shop\.example\.com/)).toBeInTheDocument();
    expect(screen.getByText("Origin mismatch rejections: 2")).toBeInTheDocument();
  });
  it("shows an identity secret once and copies the server assertion example", async () => {
    const user=userEvent.setup();
    const writeText=vi.spyOn(navigator.clipboard,"writeText").mockResolvedValue();
    mockApi({
      "GET /api/channels": { body: [websiteChannel({ id: "site-1" })] },
      "GET /api/channels/site-1/website-diagnostics": { body: { origin_rejections: 0 } },
      "POST /api/channels/site-1/website-identity-secret": { status: 201, body: { secret: "once-only-secret" } },
    });
    renderRoute(route,"/app/channels/site-1/install",<WebsiteInstallationPage />);
    await user.click(await screen.findByRole("button",{name:"Generate secret"}));
    expect(await screen.findByText("once-only-secret")).toBeInTheDocument();
    expect(screen.getByText(/Server assertion example/)).toBeInTheDocument();
    const exampleLabel=screen.getByText("Server assertion example");
    const example=exampleLabel.closest("div")?.parentElement;
    await user.click(within(example as HTMLElement).getByRole("button",{name:"Copy"}));
    expect(writeText).toHaveBeenCalledWith(expect.stringContaining("createHmac"));
    expect(screen.getByText("No visitor has loaded the widget yet.")).toBeInTheDocument();
  });
  it("does not show installation code for another channel", async () => {
    mockApi({
      "GET /api/channels": { body: [websiteChannel({ id: "other" })] },
    });
    renderRoute(
      route,
      "/app/channels/site-1/install",
      <WebsiteInstallationPage />,
    );
    expect(
      await screen.findByText("Website channel not found"),
    ).toBeInTheDocument();
    expect(screen.queryByText("Widget embed")).not.toBeInTheDocument();
  });
});
