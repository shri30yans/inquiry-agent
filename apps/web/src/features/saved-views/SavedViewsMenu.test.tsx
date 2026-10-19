import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { findRequest, mockApi } from "@/test/mockApi";
import { renderInWorkspace } from "@/test/render";
import { SavedViewsMenu } from "./SavedViewsMenu";

describe("SavedViewsMenu", () => {
  it("saves the current filters through the saved views API", async () => {
    const requests = mockApi({
      "GET /api/saved-views": { body: { items: [], can_share: true } },
      "POST /api/saved-views": { status: 201, body: { id: "view-1" } },
    });
    const onSaved = vi.fn();
    renderInWorkspace(<SavedViewsMenu scope="pipeline" filters={{ stage: "won" }} isActive={() => false} summary="the current stage filters" onApply={vi.fn()} onSaved={onSaved} />);

    await userEvent.click(await screen.findByRole("button", { name: "Saved views" }));
    await userEvent.click(await screen.findByRole("button", { name: "Save current view" }));
    const dialog = await screen.findByRole("dialog", { name: "Save view" });
    await userEvent.type(screen.getByLabelText("View name"), "Won deals");
    await userEvent.click(within(dialog).getByRole("button", { name: "Save view" }));

    await waitFor(() => { expect(onSaved).toHaveBeenCalledWith("view-1"); });
    expect(findRequest(requests, "POST", "/api/saved-views")?.body).toEqual({ scope: "pipeline", name: "Won deals", visibility: "personal", filters: { stage: "won" } });
    expect(dialog).not.toBeInTheDocument();
  });

  it("applies and deletes saved views from the menu", async () => {
    const requests = mockApi({
      "GET /api/saved-views": { body: { items: [{ id: "view-1", scope: "pipeline", name: "Won deals", visibility: "personal", owner_user_id: "u1", created_by: "u1", filters: { stage: "won" }, created_at: "2026-10-01T10:00:00Z", updated_at: "2026-10-01T10:00:00Z", can_delete: true }], can_share: false } },
      "DELETE /api/saved-views/view-1": { status: 204, body: null },
    });
    const onApply = vi.fn();
    const onDeleted = vi.fn();
    renderInWorkspace(<SavedViewsMenu scope="pipeline" filters={{ stage: "open" }} isActive={() => false} summary="the current lead filters" onApply={onApply} onDeleted={onDeleted} />);

    await userEvent.click(await screen.findByRole("button", { name: "Saved views" }));
    await userEvent.click(await screen.findByRole("button", { name: "Won deals" }));
    expect(onApply).toHaveBeenCalledWith(expect.objectContaining({ id: "view-1" }));

    await userEvent.click(await screen.findByRole("button", { name: "Saved views" }));
    await userEvent.click(await screen.findByRole("button", { name: "Delete view Won deals" }));
    await waitFor(() => { expect(findRequest(requests, "DELETE", "/api/saved-views/view-1")).toBeDefined(); });
    expect(onDeleted).not.toHaveBeenCalled();
  });
});
