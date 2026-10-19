import { describe, expect, it } from "vitest";
import { emailChannel, whatsAppChannel } from "./fixtures";
import { canSync, channelTitle, directionStatusLabel, hasSavedSetup } from "./status";

describe("channel status", () => {
  it("labels each email direction independently", () => {
    expect(directionStatusLabel("connected")).toEqual({ label: "Linked", tone: "default" });
    expect(directionStatusLabel("needs_attention").tone).toBe("destructive");
  });

  it("allows sync only for active email accounts", () => {
    expect(canSync(emailChannel())).toBe(true);
    expect(canSync(emailChannel({ status: "unverified" }))).toBe(false);
    expect(canSync(whatsAppChannel({ status: "active" }))).toBe(false);
  });

  it("knows which directions have saved settings", () => {
    expect(hasSavedSetup(emailChannel(), "inbox")).toBe(true);
    expect(hasSavedSetup(emailChannel(), "outbox")).toBe(false);
    expect(hasSavedSetup(undefined, "inbox")).toBe(false);
  });

  it("falls back to the address when there is no name", () => {
    expect(channelTitle({ name: " ", address: "a@b.co" })).toBe("a@b.co");
  });
});
