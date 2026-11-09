import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { stubFetch } from "@/test/mockApi";
import { renderRoute, workspaceUrl } from "@/test/render";
import type { ContactDetail } from "./api";
import { ContactSheet } from "./ContactSheet";

const CONTACT: ContactDetail = {
  id: "c1", display_name: "Jordan Lee", company: "Acme", notes: "", tags: ["vip"], custom_fields: { plan: "Gold" },
  lifecycle_stage: "lead", identities: [], conversations: [], created_at: "2026-10-01T10:00:00Z", updated_at: "2026-10-01T10:00:00Z", can_manage: true,
};

describe("ContactSheet", () => {
  it("saves lifecycle stage through the contact CRM endpoint", async () => {
    const calls = stubFetch((call) => {
      if (call.url.pathname === "/api/contacts/c1" && call.method === "GET") return { body: CONTACT };
      if (call.url.pathname === "/api/contacts/c1/timeline") return { body: { items: [] } };
      if (call.url.pathname === "/api/contacts/c1/lifecycle" && call.method === "POST") return { body: { ok: true } };
      return { status: 404, body: { error: "not found" } };
    });
    renderRoute("/app/*", workspaceUrl("people/c1"), <ContactSheet contactId="c1" contacts={[]} onClose={vi.fn()} />);

    await userEvent.click(await screen.findByRole("combobox", { name: "Lifecycle stage" }));
    await userEvent.click(await screen.findByRole("option", { name: "qualified" }));

    await waitFor(() => { expect(calls.find((call) => call.url.pathname === "/api/contacts/c1/lifecycle")?.body).toEqual({ stage: "qualified" }); });
  });
});
