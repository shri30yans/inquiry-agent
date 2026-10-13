import { describe, expect, it } from "vitest";
import { formatBytes, formatMinutes, formatPercent, initials, relativeTime } from "./format";

describe("relativeTime", () => {
  const now = new Date("2026-10-13T12:00:00Z");

  it.each([
    ["2026-10-13T11:59:30Z", "just now"],
    ["2026-10-13T11:15:00Z", "45m ago"],
    ["2026-10-13T07:00:00Z", "5h ago"],
    ["2026-10-10T12:00:00Z", "3d ago"],
  ])("formats %s as %s", (iso, expected) => {
    expect(relativeTime(iso, now)).toBe(expected);
  });

  it("returns an empty string for missing or invalid input", () => {
    expect(relativeTime(null, now)).toBe("");
    expect(relativeTime("not a date", now)).toBe("");
  });
});

describe("formatMinutes", () => {
  it.each([
    [null, "—"],
    [12.4, "12m"],
    [90, "1.5h"],
    [1500, "25h"],
    [4320, "3d"],
  ])("formats %s minutes as %s", (minutes, expected) => {
    expect(formatMinutes(minutes)).toBe(expected);
  });
});

describe("formatPercent", () => {
  it("rounds and handles missing values", () => {
    expect(formatPercent(66.6)).toBe("67%");
    expect(formatPercent(null)).toBe("—");
  });
});

describe("formatBytes", () => {
  it("chooses a readable unit", () => {
    expect(formatBytes(512)).toBe("512 B");
    expect(formatBytes(2048)).toBe("2 KB");
    expect(formatBytes(5 * 1024 * 1024)).toBe("5.0 MB");
  });
});

describe("initials", () => {
  it("uses first and last name", () => {
    expect(initials("Asha Mehta Rao")).toBe("AR");
    expect(initials("asha")).toBe("A");
    expect(initials("  ")).toBe("?");
  });
});
