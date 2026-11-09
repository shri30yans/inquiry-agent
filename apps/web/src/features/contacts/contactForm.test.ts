import { describe, expect, it } from "vitest";
import type { ContactDetail } from "./api";
import { draftFromContact, emptyContactDraft, parseTags, toContactInput, validateContactDraft } from "./contactForm";
import { fieldsFromRows, newRow, rowsFromFields, validateRows } from "./customFields";

function contact(overrides: Partial<ContactDetail> = {}): ContactDetail {
  return {
    id: "c1",
    display_name: "Jordan Lee",
    company: "Acme Co.",
    notes: "",
    tags: ["vip"],
    custom_fields: {},
    lifecycle_stage: "lead",
    identities: [{ kind: "email", value: "jordan@example.com", channel: "manual", verified_by: "user" }],
    conversations: [],
    created_at: "2026-10-01T10:00:00Z",
    updated_at: "2026-10-01T10:00:00Z",
    can_manage: true,
    ...overrides,
  };
}

describe("contact form", () => {
  it("needs a name or a company", () => {
    expect(validateContactDraft(emptyContactDraft(), true).display_name).toBe("Add a name or a company.");
    expect(validateContactDraft({ ...emptyContactDraft(), company: "Acme" }, true)).toEqual({});
  });

  it("validates identities only when creating", () => {
    const draft = { ...emptyContactDraft(), display_name: "Jo", email: "nope", phone: "4155552671" };
    expect(Object.keys(validateContactDraft(draft, true)).sort()).toEqual(["email", "phone"]);
    expect(validateContactDraft(draft, false)).toEqual({});
  });

  it("splits tags on commas and drops blanks and repeats", () => {
    expect(parseTags(" vip, Priority ,, vip , VIP,priority")).toEqual(["vip", "Priority"]);
  });

  it("does not send identities when editing", () => {
    const input = toContactInput(draftFromContact(contact()), false);
    expect(input).toMatchObject({ display_name: "Jordan Lee", tags: ["vip"], email: "", phone: "" });
  });

  it("prefills identities from the profile", () => {
    expect(draftFromContact(contact()).email).toBe("jordan@example.com");
  });
});

describe("custom fields", () => {
  it("keeps the type of values that were not edited", () => {
    const rows = rowsFromFields({ seats: 12, plan: "Gold", regions: ["EU", "US"] });
    expect(fieldsFromRows(rows)).toEqual({ seats: 12, plan: "Gold", regions: ["EU", "US"] });
  });

  it("stores edited values as text", () => {
    const [seats] = rowsFromFields({ seats: 12 });
    if (!seats) throw new Error("expected a row");
    expect(fieldsFromRows([{ ...seats, text: "14" }])).toEqual({ seats: "14" });
  });

  it("ignores blank rows and trims names", () => {
    expect(fieldsFromRows([newRow(), { ...newRow(), name: " Plan ", text: "Gold" }])).toEqual({ Plan: "Gold" });
  });

  it("requires unique, named fields", () => {
    expect(validateRows([{ ...newRow(), text: "Gold" }])).toBe("Give every custom field a name.");
    expect(validateRows([{ ...newRow(), name: "Plan" }, { ...newRow(), name: "Plan" }])).toMatch(/more than one field/);
  });
});
