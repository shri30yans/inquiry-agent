import { describe, expect, it } from "vitest";
import { EMPTY_FORM, formFromItem, knowledgeFormSchema, parseTags, toInput, toLocalInput, validateForm } from "./knowledgeForm";
import { knowledgeItem } from "./fixtures";

describe("knowledge form", () => {
  it("requires a title and an answer", () => {
    expect(validateForm(EMPTY_FORM)).toEqual({ title: expect.any(String) as string, body: expect.any(String) as string });
  });

  it("accepts only complete web links", () => {
    const base = { ...EMPTY_FORM, title: "T", body: "B" };
    expect(validateForm({ ...base, source_url: "example.com/policy" }).source_url).toBeDefined();
    expect(validateForm({ ...base, source_url: "ftp://example.com" }).source_url).toBeDefined();
    expect(validateForm({ ...base, source_url: "https://example.com/policy" }).source_url).toBeUndefined();
  });

  it("limits tags like the server", () => {
    const base = { ...EMPTY_FORM, title: "T", body: "B" };
    expect(validateForm({ ...base, tags: Array.from({ length: 21 }, (_, index) => `t${index}`).join(",") }).tags).toMatch(/20 tags/);
    expect(validateForm({ ...base, tags: "x".repeat(41) }).tags).toMatch(/40 characters/);
  });

  it("splits tags and drops blanks and duplicates", () => {
    expect(parseTags(" shipping, , Shipping,delivery ")).toEqual(["shipping", "delivery"]);
  });

  it("round-trips an item through the form", () => {
    const item = knowledgeItem({ expires_at: "2026-12-31T17:30:00.000Z" });
    const input = toInput(formFromItem(item));
    expect(input).toMatchObject({ title: item.title, tags: ["shipping"], source_url: "" });
    expect(input.expires_at).toBe("2026-12-31T17:30:00.000Z");
  });

  it("clears the expiry when the field is empty", () => {
    expect(toInput({ ...EMPTY_FORM, title: "T", body: "B" }).expires_at).toBeNull();
    expect(toLocalInput(null)).toBe("");
  });

  it("validates and serializes the review date", () => {
    const values = { ...EMPTY_FORM, title: "Shipping", body: "We ship in 3 days.", review_by: "2027-03-15" };
    expect(knowledgeFormSchema.safeParse(values).success).toBe(true);
    expect(toInput(values).review_by).not.toBeNull();
    expect(validateForm({ ...values, review_by: "not-a-date" }).review_by).toBeDefined();
  });
});
