import { describe, expect, it } from "vitest";
import { channelShares, formatHours } from "./metrics";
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
