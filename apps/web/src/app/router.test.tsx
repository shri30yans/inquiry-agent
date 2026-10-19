import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import { createMemoryRouter, RouterProvider } from "react-router";
import { describe, expect, it } from "vitest";
import { sessionKey, type Session } from "@/features/session/api";
import { stubFetch } from "@/test/mockApi";
import { TEST_WORKSPACE, WORKSPACE_ID } from "@/test/render";
import { appRoutes } from "./router";
import { ThemeProvider } from "@/shared/lib/theme";

const TEST_SESSION: Session = {
  user: { id: "user-1", name: "Ada Lovelace" },
  account: { ...TEST_WORKSPACE },
  workspaces: [TEST_WORKSPACE],
};

function renderApp(url: string, session: Session | null = TEST_SESSION) {
  stubFetch((request) => request.url.pathname === "/api/presence/heartbeat"
    ? { status: 204 }
    : { status: 404, body: { error: "No route configured for this screen test." } });
  const client = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
  client.setQueryData(sessionKey, session);
  const router = createMemoryRouter(appRoutes, { initialEntries: [url] });

  render(
    <QueryClientProvider client={client}>
      <ThemeProvider><RouterProvider router={router} /></ThemeProvider>
    </QueryClientProvider>,
  );
  return router;
}

describe("account routes", () => {
  it("gates signed-out users from nested account pages", async () => {
    const router = renderApp("/app/inbox", null);

    await waitFor(() => { expect(router.state.location.pathname).toBe("/app/login"); });
    expect(await screen.findByRole("heading", { name: "Sign in to Inquiry" })).toBeInTheDocument();
  });

  it("sends an already signed-in user from login to Today without an error state", async () => {
    const router = renderApp("/app/login");

    expect(await screen.findByRole("heading", { name: "Today" })).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/app");
    expect(screen.queryByText("This could not be loaded")).not.toBeInTheDocument();
  });

  it("renders Today directly at /app without redirecting back to itself", async () => {
    const router = renderApp("/app");

    expect(await screen.findByRole("heading", { name: "Today" })).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/app");
    const primaryNavigation = screen.getByRole("navigation", { name: "Primary navigation" });
    expect(primaryNavigation).toBeInTheDocument();
    const todayLink = within(primaryNavigation).getByRole("link", { name: "Today" });
    expect(todayLink).toHaveAttribute("href", "/app");
    expect(todayLink).toHaveClass("active");
    expect(todayLink.className).not.toContain("isActive");
  });

  it("reserves a fixed rail and keeps navigation icons anchored", async () => {
    renderApp("/app");
    const navigation = await screen.findByRole("navigation", { name: "Primary navigation" });
    const todayLink = within(navigation).getByRole("link", { name: "Today" });
    const iconSlot = todayLink.querySelector<HTMLElement>("[data-sidebar-icon]");
    expect(navigation.parentElement).toHaveClass("w-14");
    expect(navigation).toHaveAttribute("data-open", "false");
    expect(iconSlot).toBeInTheDocument();
    expect(within(navigation).getByText("Today")).toBeInTheDocument();
  });

  it("renders channels only at the canonical account route", async () => {
    const router = renderApp("/app/channels?connect=email");

    expect(await screen.findByRole("heading", { name: "Channels" })).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/app/channels");
    expect(router.state.location.search).toBe("?connect=email");
  });

  it("does not alias retired workspace-scoped URLs", async () => {
    const router = renderApp(`/app/${WORKSPACE_ID}/inbox/c1?filter=mine`);

    expect(await screen.findByText("This page doesn't exist")).toBeInTheDocument();
    expect(router.state.location.pathname).toBe(`/app/${WORKSPACE_ID}/inbox/c1`);
  });

  it("does not retain the removed global assistant settings route", async () => {
    const router = renderApp("/app/settings/assistant");

    expect(await screen.findByText("This page doesn't exist")).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/app/settings/assistant");
  });
});

describe("assistant hierarchy", () => {
  it.each([
    ["/app/assistant", "Assistant"],
    ["/app/assistant/policies", "Response policies"],
    ["/app/assistant/rules", "Message rules"],
    ["/app/assistant/agents", "AI agents"],
  ])("opens %s directly", async (url, title) => {
    const router = renderApp(url);
    expect(await screen.findByRole("heading", { name: title, level: 1 })).toBeInTheDocument();
    expect(router.state.location.pathname).toBe(url);
  });

  it.each(["/app/automations", "/app/knowledge", "/app/escalations", "/app/settings/escalation-rules"])("removes superseded route %s", async (url) => {
    const router = renderApp(url);
    expect(await screen.findByText("This page doesn't exist")).toBeInTheDocument();
    expect(router.state.location.pathname).toBe(url);
  });
});
