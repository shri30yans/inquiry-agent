import { describe, expect, it } from "vitest";
import { draftFromLead, emptyDraft, fromLocalInput, toLeadUpdate, toLocalInput, toNewLead, validateDraft } from "./leadForm";
import { testLead } from "./testLead";

describe("lead form", () => {
  it("requires a title, a currency code and a reason for lost leads", () => {
    const errors = validateDraft({ ...emptyDraft("lost"), currency: "US" });
    expect(Object.keys(errors).sort()).toEqual(["currency", "loss_reason", "title"]);
  });

  it("rejects amounts the currency cannot hold", () => {
    expect(validateDraft({ ...emptyDraft(), title: "Deal", value: "10.5", currency: "JPY" }).value).toMatch(/whole amount/);
    expect(validateDraft({ ...emptyDraft(), title: "Deal", value: "10.50", currency: "USD" })).toEqual({});
  });

  it("builds a create request with minor units and trimmed text", () => {
    const body = toNewLead({ ...emptyDraft(), title: "  Deal ", value: "99.90", currency: "eur", loss_reason: "ignored" });
    expect(body).toMatchObject({ title: "Deal", value_minor: 9990, currency: "EUR", stage: "new", loss_reason: "", follow_up_at: null });
  });

  it("sends nothing when no field changed", () => {
    const lead = testLead({ follow_up_at: "2026-10-20T09:30:00Z" });
    expect(toLeadUpdate(lead, draftFromLead(lead))).toBeNull();
  });

  it("sends only changed fields with the version it was loaded at", () => {
    const lead = testLead();
    const update = toLeadUpdate(lead, { ...draftFromLead(lead), title: "Bigger redesign", stage: "proposal" });
    expect(update).toEqual({ title: "Bigger redesign", stage: "proposal", expected_updated_at: lead.updated_at });
  });

  it("clears the value and follow-up when they are emptied", () => {
    const lead = testLead({ follow_up_at: "2026-10-20T09:30:00Z" });
    const update = toLeadUpdate(lead, { ...draftFromLead(lead), value: "", follow_up_at: "" });
    expect(update).toMatchObject({ clear_value: true, clear_follow_up: true });
  });

  it("sends the loss reason with a move to lost", () => {
    const lead = testLead();
    const update = toLeadUpdate(lead, { ...draftFromLead(lead), stage: "lost", loss_reason: "Chose a competitor" });
    expect(update).toMatchObject({ stage: "lost", loss_reason: "Chose a competitor" });
  });

  it("converts follow-up times between ISO and local input values", () => {
    const local = toLocalInput("2026-10-20T09:30:00Z");
    expect(local).toMatch(/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}$/);
    expect(fromLocalInput(local)).toBe("2026-10-20T09:30:00.000Z");
    expect(fromLocalInput("")).toBeNull();
  });
});
