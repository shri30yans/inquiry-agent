import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { stubFetch } from "@/test/mockApi";
import { renderRoute, workspaceUrl } from "@/test/render";
import type { ContactDetail, ContactListItem } from "./api";
import { ContactsPage } from "./ContactsPage";

const ITEM: ContactListItem = { id: "c1", display_name: "Jordan Lee", company: "Acme Co.", notes: "", tags: ["vip"], custom_fields: { plan: "Gold" }, lifecycle_stage: "lead", conversation_count: 1, last_active_at: null, updated_at: "2026-10-01T10:00:00Z" };
const DETAIL: ContactDetail = { ...ITEM, identities: [{ kind: "email", value: "jordan@example.com", channel: "manual", verified_by: "user" }], conversations: [], created_at: ITEM.updated_at, can_manage: true };

describe("ContactsPage", () => {
  it("searches contacts and opens typed CRM context in the detail sheet", async () => {
    stubFetch((call) => {
      if (call.url.pathname === "/api/contacts" && call.method === "GET") return { body: { items: [ITEM], can_manage: true, has_more: false } };
      if (call.url.pathname === "/api/contacts/c1" && call.method === "GET") return { body: DETAIL };
      if (call.url.pathname === "/api/contact-field-definitions") return { body: { items: [{ id: "f1", name: "plan", type: "choice", choices: ["Gold", "Silver"] }] } };
      if (call.url.pathname === "/api/contacts/c1/timeline") return { body: { items: [] } };
      return { status: 404, body: { error: "not found" } };
    });
    renderRoute("/app/people/:contactId?", workspaceUrl("people"), <ContactsPage />);

    expect(await screen.findByRole("button", { name: "Jordan Lee" })).toBeInTheDocument();
    await userEvent.type(screen.getByRole("searchbox", { name: "Search contacts" }), "Jordan");
    await userEvent.click(screen.getByRole("button", { name: "Jordan Lee" }));

    const sheet = await screen.findByRole("dialog", { name: "Jordan Lee" });
    expect(within(sheet).getByText("Gold")).toBeInTheDocument();
    expect(within(sheet).getByText("choice")).toBeInTheDocument();
    expect(within(sheet).getByText("vip")).toBeInTheDocument();
  });
});
