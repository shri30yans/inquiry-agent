import { describe, expect, it } from "vitest";
import { currencyDigits, parseMajorInput, toMajorInput, totalsByCurrency } from "./money";

describe("money", () => {
  it("knows each currency's minor digits", () => {
    expect(currencyDigits("USD")).toBe(2);
    expect(currencyDigits("JPY")).toBe(0);
    expect(currencyDigits("ZZ1")).toBe(2);
  });

  it("parses typed amounts into minor units", () => {
    expect(parseMajorInput("", "USD")).toBeNull();
    expect(parseMajorInput("1250", "USD")).toBe(125000);
    expect(parseMajorInput("12.5", "USD")).toBe(1250);
    expect(parseMajorInput("0.07", "USD")).toBe(7);
    expect(parseMajorInput("500", "JPY")).toBe(500);
  });

  it("rejects negative, malformed or over-precise amounts", () => {
    expect(parseMajorInput("-1", "USD")).toBeUndefined();
    expect(parseMajorInput("1.234", "USD")).toBeUndefined();
    expect(parseMajorInput("5.5", "JPY")).toBeUndefined();
    expect(parseMajorInput("1e3", "USD")).toBeUndefined();
  });

  it("round-trips a stored value through the input text", () => {
    expect(toMajorInput(125000, "USD")).toBe("1250.00");
    expect(parseMajorInput(toMajorInput(125000, "USD"), "USD")).toBe(125000);
  });

  it("totals values per currency and skips empty values", () => {
    const totals = totalsByCurrency([
      { value_minor: 100, currency: "USD" },
      { value_minor: null, currency: "USD" },
      { value_minor: 250, currency: "USD" },
      { value_minor: 900, currency: "EUR" },
    ]);
    expect([...totals]).toEqual([
      ["USD", 350],
      ["EUR", 900],
    ]);
  });
});
