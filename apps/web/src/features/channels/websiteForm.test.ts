import { describe, expect, it } from "vitest";
import { toWebsiteInput, validateWebsiteDraft, websiteDraftFrom, widgetForegroundColor, type WebsiteDraft } from "./websiteForm";

const valid: WebsiteDraft = {
  name: "Customer support",
  allowedOrigins: "https://shop.example.com\nhttps://www.example.com",
  widget: { launcher_label: "Chat", title: "Chat with us", greeting: "Hi there! How can we help?", color: "#2563eb", secondary_color: "#0f8278", roundness: "rounded", send_icon: "arrow-up" },
};

describe("website channel form", () => {
  it("accepts HTTPS origins and builds the public settings payload", () => {
    expect(validateWebsiteDraft(valid)).toEqual({});
    expect(toWebsiteInput(valid)).toEqual({
      name: "Customer support",
      settings: {
        allowed_origins: ["https://shop.example.com", "https://www.example.com"],
        widget: { launcher_label: "Chat", title: "Chat with us", greeting: "Hi there! How can we help?", color: "#2563eb", secondary_color: "#0f8278", roundness: "rounded", send_icon: "arrow-up" },
      },
    });
  });

  it("restores saved widget appearance and supplies defaults for older channels", () => {
    expect(websiteDraftFrom({ name: "Legacy", settings: { allowed_origins: ["https://shop.example.com"] } }).widget).toEqual(valid.widget);
    expect(websiteDraftFrom({
      name: "Custom",
      settings: {
        allowed_origins: [],
        widget: { launcher_label: "Talk to us", title: "Support", greeting: "Welcome", color: "#123abc", secondary_color: "#d97706", roundness: "soft", send_icon: "paper-plane" },
      },
    }).widget).toEqual({ launcher_label: "Talk to us", title: "Support", greeting: "Welcome", color: "#123abc", secondary_color: "#d97706", roundness: "soft", send_icon: "paper-plane" });
  });

  it("allows HTTP only for loopback development origins", () => {
    expect(validateWebsiteDraft({ ...valid, name: "Local", allowedOrigins: "http://localhost:3000\nhttp://127.0.0.1:5173" })).toEqual({});
    expect(validateWebsiteDraft({ ...valid, name: "Insecure", allowedOrigins: "http://shop.example.com" }).allowedOrigins).toMatch(/bare HTTPS origin/i);
  });

  it("rejects missing, malformed, path-based, and duplicate origins", () => {
    expect(validateWebsiteDraft({ ...valid, name: "", allowedOrigins: "" })).toMatchObject({ name: "Enter a display name.", allowedOrigins: "Add at least one allowed origin." });
    expect(validateWebsiteDraft({ ...valid, name: "Site", allowedOrigins: "https://example.com/path" }).allowedOrigins).toMatch(/bare HTTPS origin/i);
    expect(validateWebsiteDraft({ ...valid, name: "Site", allowedOrigins: "https://example.com\nhttps://example.com" }).allowedOrigins).toMatch(/duplicate/i);
  });

  it("validates widget text and color while allowing multiline greetings", () => {
    expect(validateWebsiteDraft({ ...valid, widget: { ...valid.widget, launcher_label: "" } }).widgetLauncherLabel).toBe("Enter a launcher label.");
    expect(validateWebsiteDraft({ ...valid, widget: { ...valid.widget, greeting: "Welcome\nvisitor" } }).widgetGreeting).toBeUndefined();
    expect(validateWebsiteDraft({ ...valid, widget: { ...valid.widget, greeting: "Welcome\u0001visitor" } }).widgetGreeting).toMatch(/control characters/i);
    expect(validateWebsiteDraft({ ...valid, widget: { ...valid.widget, color: "blue" } }).widgetColor).toMatch(/six-digit hex/i);
    expect(validateWebsiteDraft({ ...valid, widget: { ...valid.widget, secondary_color: "green" } }).widgetSecondaryColor).toMatch(/six-digit hex/i);
  });

  it("chooses readable foreground text for light and dark brand colors", () => {
    expect(widgetForegroundColor("#2563eb")).toBe("#ffffff");
    expect(widgetForegroundColor("#ffff00")).toBe("#111827");
  });
});
