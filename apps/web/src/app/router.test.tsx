import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import { createMemoryRouter, RouterProvider } from "react-router";
import { describe, expect, it } from "vitest";
import { ToastProvider } from "@/shared/ui/Toast";
import { sessionKey, type Session } from "@/features/session/api";
import { stubFetch } from "@/test/mockApi";
import { TEST_WORKSPACE, WORKSPACE_ID } from "@/test/render";
import { appRoutes } from "./router";

const TEST_SESSION: Session = {
  user: { id: "user-1", name: "Ada Lovelace" },
  account: { ...TEST_WORKSPACE },
  workspaces: [TEST_WORKSPACE],
};

function renderApp(url: string, session: Session | null = TEST_SESSION) {
  stubFetch(() => ({ status: 404, body: { error: "No route configured for this screen test." } }));
  const client = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
  client.setQueryData(sessionKey, session);
  const router = createMemoryRouter(appRoutes, { initialEntries: [url] });

  render(
    <QueryClientProvider client={client}>
      <ToastProvider>
        <RouterProvider router={router} />
      </ToastProvider>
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

  it("sends an already signed-in user from login to Home without an error state", async () => {
    const router = renderApp("/app/login");

    expect(await screen.findByRole("heading", { name: "Home" })).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/app");
    expect(screen.queryByText("This could not be loaded")).not.toBeInTheDocument();
  });

  it("renders Home directly at /app without redirecting back to itself", async () => {
    const router = renderApp("/app");

    expect(await screen.findByRole("heading", { name: "Home" })).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/app");
    expect(screen.getByRole("navigation", { name: "Primary navigation" })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Home" })).toHaveAttribute("href", "/app");
  });

  it("opens nested account routes without requiring a workspace id", async () => {
    const router = renderApp("/app/settings/channels?connect=email");

    await waitFor(() => { expect(router.state.location.pathname).toBe("/app/settings/channels"); });
    expect(router.state.errors).toBeNull();
    expect(router.state.location.search).toBe("?connect=email");
    expect(await screen.findAllByText("Acme")).toHaveLength(2);
    expect(screen.getByRole("link", { name: "Settings" })).toHaveAttribute("href", "/app/settings");
  });

  it("normalizes a legacy URL only when it names the active account and keeps its search", async () => {
    const router = renderApp(`/app/${WORKSPACE_ID}/inbox/c1?filter=mine`);

    await waitFor(() => {
      expect(router.state.location.pathname).toBe("/app/inbox/c1");
      expect(router.state.location.search).toBe("?filter=mine");
    });
  });

  it("does not switch accounts for a legacy link to another membership", async () => {
    const otherWorkspace = { id: "22222222-2222-4222-8222-222222222222", name: "Other", role: "admin" as const };
    const router = renderApp(`/app/${otherWorkspace.id}/inbox`, { ...TEST_SESSION, workspaces: [...TEST_SESSION.workspaces, otherWorkspace] });

    expect(await screen.findByText("This link belongs to a different account")).toBeInTheDocument();
    expect(router.state.location.pathname).toBe(`/app/${otherWorkspace.id}/inbox`);
  });
});
