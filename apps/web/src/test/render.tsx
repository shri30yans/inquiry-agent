import type { ReactNode } from "react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render } from "@testing-library/react";
import { createMemoryRouter, RouterProvider } from "react-router";
import type { Role, Workspace } from "@/features/session/api";
import { WorkspaceContext } from "@/features/session/workspace";
import { ThemeProvider } from "@/shared/lib/theme";
import { Toaster } from "@/shared/ui/sonner";

export const WORKSPACE_ID = "11111111-1111-4111-8111-111111111111";

export const TEST_WORKSPACE: Workspace = { id: WORKSPACE_ID, name: "Acme", role: "owner" };

/** An absolute URL inside the test workspace, e.g. workspaceUrl("inbox/c1"). */
export function workspaceUrl(path = ""): string {
  return `/app/${path}`;
}

interface RenderOptions {
  /** The signed-in member's role in the test workspace. Defaults to owner. */
  role?: Role;
}

/**
 * Renders `element` for one route pattern at `url`, inside the providers the
 * app shell supplies, with a fresh query cache. Returns the router so tests
 * can assert on the location.
 */
export function renderRoute(routePath: string, url: string, element: ReactNode, { role = TEST_WORKSPACE.role }: RenderOptions = {}) {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
  const accountRoutePath = routePath.replace(/\/:workspaceId(?=\/|$)/g, "");
  const router = createMemoryRouter([{ path: accountRoutePath, element }], { initialEntries: [url] });
  render(
    <QueryClientProvider client={client}>
      <ThemeProvider>
        <WorkspaceContext value={{ ...TEST_WORKSPACE, role }}>
          <RouterProvider router={router} />
          <Toaster position="bottom-right" richColors closeButton />
        </WorkspaceContext>
      </ThemeProvider>
    </QueryClientProvider>,
  );
  return router;
}

/** Renders a screen that does not read route params, at `path` inside the test workspace. */
export function renderInWorkspace(element: ReactNode, { path = "", ...options }: RenderOptions & { path?: string } = {}) {
  return renderRoute("/app/*", workspaceUrl(path), element, options);
}

/** The router's current path and query, e.g. "/app/<workspace>/pipeline?stage=won". */
export function currentUrl(router: ReturnType<typeof renderRoute>): string {
  return router.state.location.pathname + router.state.location.search;
}
