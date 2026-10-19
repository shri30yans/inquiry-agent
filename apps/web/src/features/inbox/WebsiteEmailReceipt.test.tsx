import { describe, expect, it } from "vitest";
import { screen } from "@testing-library/react";
import { mockApi } from "@/test/mockApi";
import { renderInWorkspace } from "@/test/render";
import { WebsiteEmailReceipt } from "./WebsiteEmailReceipt";

const CONVERSATION_ID = "22222222-2222-4222-8222-222222222222";

describe("WebsiteEmailReceipt", () => {
  it("shows the outbox receipt state for a visitor transcript", async () => {
    mockApi({
      [`GET /api/conversations/${CONVERSATION_ID}/website-email`]: () => ({ body: { receipt: { state: "queued", opted_in_at: "2026-10-17T00:00:00Z" } } }),
    });
    renderInWorkspace(<WebsiteEmailReceipt conversationId={CONVERSATION_ID} />);
    expect(await screen.findByRole("status")).toHaveTextContent("Visitor emailed · Queued");
  });
});
