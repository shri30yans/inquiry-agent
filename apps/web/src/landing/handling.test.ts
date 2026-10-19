import { describe, expect, it } from "vitest";
import { demoInquiries } from "./demo-inquiries";
import { resolveMessage } from "./handling";

describe("resolveMessage", () => {
  it("resolves every demo inquiry to exactly one path", () => {
    const paths = Object.fromEntries(demoInquiries.map((inquiry) => [inquiry.id, resolveMessage(inquiry.message).path]));
    expect(paths).toEqual({ move: "answered", hours: "answered", first: "answered", refund: "approval", complaint: "person", under16: "person" });
  });

  it("hands unmatched questions to a person instead of guessing", () => {
    const resolution = resolveMessage("Do you offer massage for horses?");
    expect(resolution.path).toBe("person");
    expect(resolution.reply).toBeUndefined();
  });

  it("sends people-only topics to a person even when a known answer also matches", () => {
    expect(resolveMessage("I'm unhappy, I want to cancel and get a refund").path).toBe("person");
  });

  it("is deterministic regardless of case", () => {
    expect(resolveMessage("WHAT ARE YOUR OPENING HOURS?")).toEqual(resolveMessage("what are your opening hours?"));
  });
});
