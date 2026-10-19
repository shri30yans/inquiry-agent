import { describe, expect, it } from "vitest";
import { automationRate, channelShares, formatHours, handlingShares } from "./metrics";
import { parsePeriod } from "./period";

describe("parsePeriod", () => {
  it("accepts only the ranges the API allows", () => {
    expect(parsePeriod("7")).toBe(7);
    expect(parsePeriod("90")).toBe(90);
    expect(parsePeriod("14")).toBe(30);
    expect(parsePeriod(null)).toBe(30);
    expect(parsePeriod("7.0")).toBe(30);
  });
});

describe("channelShares", () => {
  it("orders channels by volume with their share of the total", () => {
    expect(channelShares({ email: 1, whatsapp: 3 })).toEqual([
      { channel: "whatsapp", label: "WhatsApp", count: 3, percent: 75 },
      { channel: "email", label: "Email", count: 1, percent: 25 },
    ]);
  });

  it("returns nothing when there were no inbound messages", () => {
    expect(channelShares({})).toEqual([]);
    expect(channelShares({ email: 0 })).toEqual([]);
  });
});

describe("formatHours", () => {
  it("shows a dash when there is no average", () => {
    expect(formatHours(null)).toBe("—");
    expect(formatHours(0.5)).toBe("30m");
    expect(formatHours(72)).toBe("3d");
  });
});

describe("handlingShares", () => {
  const handledBy = { known_answer: 1, agent: 1, teammate: 1, handed_off: 1, no_reply: 0 };

  it("shares sum to the conversations received and drive the automation rate", () => {
    const shares = handlingShares(handledBy);
    expect(shares.map((share) => share.percent)).toEqual([25, 25, 25, 25, 0]);
    expect(automationRate(shares)).toBe(50);
  });

  it("has no rate when nothing was received", () => {
    const shares = handlingShares({ known_answer: 0, agent: 0, teammate: 0, handed_off: 0, no_reply: 0 });
    expect(shares).toEqual([]);
    expect(automationRate(shares)).toBeNull();
  });
});
