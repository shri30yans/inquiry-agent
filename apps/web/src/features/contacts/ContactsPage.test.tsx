import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { stubFetch, type RecordedRequest } from "@/test/mockApi";
import { currentUrl, renderRoute, workspaceUrl } from "@/test/render";
import type { ContactDetail, ContactListItem } from "./api";
import { ContactsPage } from "./ContactsPage";

const CONVERSATION_ID = "1a2b3c4d-1d0e-4b1e-9b8a-6e0c0d1f2a3b";

const ITEM: ContactListItem = {
  id: "c1",
  display_name: "Jordan Lee",
  company: "Acme Co.",
  notes: "",
  tags: ["vip"],
  custom_fields: { plan: "Gold" },
  conversation_count: 1,
  last_active_at: null,
  updated_at: "2026-10-01T10:00:00Z",
};

const DETAIL: ContactDetail = {
  ...ITEM,
  notes: "Prefers email",
  identities: [{ kind: "email", value: "jordan@example.com", channel: "manual", verified_by: "user" }],
  conversations: [{ id: CONVERSATION_ID, channel: "email", subject: "Renewal quote", status: "open", last_message_at: null, preview: "Can you resend it?" }],
  created_at: "2026-10-01T10:00:00Z",
  can_manage: true,
};

function api(canManage = true) {
  return stubFetch((call) => ({ body: respond(call, canManage) }));
}

function respond(call: RecordedRequest, canManage: boolean): unknown {
  const path = call.url.pathname;
  if (path === "/api/saved-views") return { items: [], can_share: canManage };
  if (path === "/api/contacts" && call.method === "GET") {
    const q = call.url.searchParams.get("q") ?? "";
    return { items: q && !ITEM.display_name.toLowerCase().includes(q) ? [] : [ITEM], can_manage: canManage, has_more: false };
  }
  if (path === "/api/contacts" && call.method === "POST") return { id: "c2" };
  if (path === "/api/contacts/c1") return call.method === "GET" ? { ...DETAIL, can_manage: canManage } : { ok: true };
  return {};
}

function renderContacts(url = workspaceUrl("contacts")) {
  return renderRoute("/app/:workspaceId/contacts/:contactId?", url, <ContactsPage />, { role: "admin" });
}

describe("ContactsPage", () => {
  it("opens a contact as a URL segment and links its conversations to the inbox", async () => {
    api();
    const router = renderContacts();
    await userEvent.click(await screen.findByRole("link", { name: /Jordan Lee/ }));

    expect(currentUrl(router)).toBe(workspaceUrl("contacts/c1"));
    const profile = await screen.findByRole("region", { name: "Jordan Lee" });
    expect(within(profile).getByText("jordan@example.com")).toBeInTheDocument();
    expect(within(profile).getByText("Gold")).toBeInTheDocument();
    expect(within(profile).getByRole("link", { name: /Renewal quote/ })).toHaveAttribute("href", workspaceUrl(`inbox/${CONVERSATION_ID}`));
  });

  it("keeps the search in the URL and explains an empty result", async () => {
    api();
    const router = renderContacts();
    await screen.findByRole("link", { name: /Jordan Lee/ });

    await userEvent.type(screen.getByLabelText("Search contacts"), "zed");

    expect(await screen.findByText("No contacts match “zed”")).toBeInTheDocument();
    expect(currentUrl(router)).toBe(workspaceUrl("contacts?q=zed"));
  });

  it("adds a contact and opens its profile", async () => {
    const calls = api();
    const router = renderContacts();
    await userEvent.click(await screen.findByRole("button", { name: "Add contact" }));

    const dialog = await screen.findByRole("dialog", { name: "Add contact" });
    await userEvent.type(within(dialog).getByLabelText("Name"), "Priya Shah");
    await userEvent.type(within(dialog).getByLabelText(/^Phone/), "+14155552671");
    await userEvent.type(within(dialog).getByLabelText(/^Tags/), "lead, vip");
    await userEvent.click(within(dialog).getByRole("button", { name: "Add field" }));
    await userEvent.type(within(dialog).getByLabelText("Field 1 name"), "Plan");
    await userEvent.type(within(dialog).getByLabelText("Field 1 value"), "Silver");
    await userEvent.click(within(dialog).getByRole("button", { name: "Add contact" }));

    await waitFor(() => {
      expect(currentUrl(router)).toBe(workspaceUrl("contacts/c2"));
    });
    expect(calls.find((call) => call.method === "POST")?.body).toEqual({
      display_name: "Priya Shah",
      company: "",
      notes: "",
      tags: ["lead", "vip"],
      custom_fields: { Plan: "Silver" },
      email: "",
      phone: "+14155552671",
    });
  });

  it("edits a profile without sending identities", async () => {
    const calls = api();
    renderContacts(workspaceUrl("contacts/c1"));
    await userEvent.click(await screen.findByRole("button", { name: "Edit contact" }));

    const dialog = await screen.findByRole("dialog", { name: "Edit contact" });
    expect(within(dialog).getByLabelText("Email")).toBeDisabled();
    await userEvent.clear(within(dialog).getByLabelText(/^Notes/));
    await userEvent.type(within(dialog).getByLabelText(/^Notes/), "Renewal in March");
    await userEvent.click(within(dialog).getByRole("button", { name: "Save contact" }));

    await screen.findByText("Saved contact “Jordan Lee”");
    expect(calls.find((call) => call.method === "PATCH")?.body).toMatchObject({ notes: "Renewal in March", custom_fields: { plan: "Gold" }, email: "", phone: "" });
  });

  it("hides management actions from people who cannot manage contacts", async () => {
    api(false);
    renderContacts(workspaceUrl("contacts/c1"));
    await screen.findByRole("region", { name: "Jordan Lee" });
    expect(screen.queryByRole("button", { name: "Add contact" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Edit contact" })).not.toBeInTheDocument();
  });
});
