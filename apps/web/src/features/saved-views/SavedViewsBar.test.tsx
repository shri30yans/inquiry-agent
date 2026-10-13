import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { findRequest, mockApi } from "@/test/mockApi";
import { renderInWorkspace } from "@/test/render";
import type { SavedView } from "./api";
import { SavedViewsBar } from "./SavedViewsBar";

const won: SavedView = {
  id: "v1",
  scope: "pipeline",
  name: "Won deals",
  visibility: "shared",
  owner_user_id: null,
  created_by: "u1",
  filters: { stage: "won" },
  created_at: "2026-10-01T10:00:00Z",
  updated_at: "2026-10-01T10:00:00Z",
  can_delete: true,
};

function renderBar(props: Partial<Parameters<typeof SavedViewsBar>[0]> = {}) {
  const handlers = { onApply: vi.fn(), onSaved: vi.fn(), onDeleted: vi.fn() };
  renderInWorkspace(
    <SavedViewsBar scope="pipeline" filters={{ stage: "won" }} isActive={() => false} summary="the current stage filter" {...handlers} {...props} />,
  );
  return handlers;
}

describe("SavedViewsBar", () => {
  it("applies a chosen view and saves the current filters under a name", async () => {
    let views = [won];
    const requests = mockApi({
      "GET /api/saved-views": () => ({ body: { items: views, can_share: true } }),
      "POST /api/saved-views": () => {
        views = [won, { ...won, id: "v2", name: "Mine", visibility: "personal" }];
        return { status: 201, body: { id: "v2" } };
      },
    });
    const user = userEvent.setup();
    const { onApply, onSaved } = renderBar();

    await user.selectOptions(await screen.findByLabelText("Saved view"), await screen.findByRole("option", { name: "Won deals" }));
    expect(onApply).toHaveBeenCalledWith(won);

    await user.click(screen.getByRole("button", { name: "Save view" }));
    const dialog = screen.getByRole("dialog", { name: "Save view" });
    expect(dialog).toHaveTextContent("Saves the current stage filter so you can return to them in one step.");
    await user.click(within(dialog).getByRole("button", { name: "Save view" }));
    expect(within(dialog).getByText("Name this view.")).toBeInTheDocument();

    await user.type(within(dialog).getByLabelText("View name"), "Mine");
    await user.click(within(dialog).getByRole("button", { name: "Save view" }));

    await waitFor(() => {
      expect(onSaved).toHaveBeenCalledWith("v2");
    });
    expect(findRequest(requests, "POST", "/api/saved-views")?.body).toEqual({ scope: "pipeline", name: "Mine", visibility: "personal", filters: { stage: "won" } });
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });

  it("marks the active view, blocks saving it again and deletes it", async () => {
    let views = [won];
    mockApi({
      "GET /api/saved-views": () => ({ body: { items: views, can_share: false } }),
      "DELETE /api/saved-views/v1": () => {
        views = [];
        return { status: 204 };
      },
    });
    const user = userEvent.setup();
    const { onDeleted } = renderBar({ isActive: (view) => view.id === "v1" });

    await waitFor(() => {
      expect(screen.getByLabelText("Saved view")).toHaveValue("v1");
    });
    expect(screen.getByRole("button", { name: "Save view" })).toBeDisabled();

    await user.click(screen.getByRole("button", { name: "Delete view" }));
    expect(await screen.findByText("Deleted view “Won deals”")).toBeInTheDocument();
    expect(onDeleted).toHaveBeenCalled();
  });

  it("needs a filter before a view can be saved", async () => {
    mockApi({ "GET /api/saved-views": () => ({ body: { items: [], can_share: true } }) });
    renderBar({ filters: {} });

    expect(await screen.findByRole("option", { name: "No saved views yet" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Save view" })).toHaveAttribute("title", "Apply a filter or search first");
    expect(screen.getByRole("button", { name: "Save view" })).toBeDisabled();
  });
});
