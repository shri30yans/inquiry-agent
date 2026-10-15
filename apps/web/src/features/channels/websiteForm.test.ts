import { describe, expect, it } from "vitest";
import { toWebsiteInput, validateWebsiteDraft, type WebsiteDraft } from "./websiteForm";

const valid: WebsiteDraft = { name: "Customer support", allowedOrigins: "https://shop.example.com\nhttps://www.example.com" };

describe("website channel form", () => {
  it("accepts HTTPS origins and builds the public settings payload", () => {
    expect(validateWebsiteDraft(valid)).toEqual({});
    expect(toWebsiteInput(valid)).toEqual({
      name: "Customer support",
      settings: { allowed_origins: ["https://shop.example.com", "https://www.example.com"] },
    });
  });

  it("allows HTTP only for loopback development origins", () => {
    expect(validateWebsiteDraft({ name: "Local", allowedOrigins: "http://localhost:3000\nhttp://127.0.0.1:5173" })).toEqual({});
    expect(validateWebsiteDraft({ name: "Insecure", allowedOrigins: "http://shop.example.com" }).allowedOrigins).toMatch(/bare HTTPS origin/i);
  });

  it("rejects missing, malformed, path-based, and duplicate origins", () => {
    expect(validateWebsiteDraft({ name: "", allowedOrigins: "" })).toMatchObject({ name: "Enter a display name.", allowedOrigins: "Add at least one allowed origin." });
    expect(validateWebsiteDraft({ name: "Site", allowedOrigins: "https://example.com/path" }).allowedOrigins).toMatch(/bare HTTPS origin/i);
    expect(validateWebsiteDraft({ name: "Site", allowedOrigins: "https://example.com\nhttps://example.com" }).allowedOrigins).toMatch(/duplicate/i);
  });
});
