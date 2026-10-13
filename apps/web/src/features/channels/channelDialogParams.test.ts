import { describe, expect, it } from "vitest";
import { channelDialogParams, parseChannelDialog } from "./channelDialogParams";

describe("parseChannelDialog", () => {
  it("opens an existing account by id", () => {
    expect(parseChannelDialog(new URLSearchParams("channel=abc"))).toEqual({ mode: "edit", id: "abc" });
  });

  it("prefers the account over a connect request", () => {
    expect(parseChannelDialog(new URLSearchParams("connect=email&channel=abc"))).toEqual({ mode: "edit", id: "abc" });
  });

  it("opens a new connection for known kinds only", () => {
    expect(parseChannelDialog(new URLSearchParams("connect=whatsapp"))).toEqual({ mode: "connect", kind: "whatsapp" });
    expect(parseChannelDialog(new URLSearchParams("connect=sms"))).toBeNull();
    expect(parseChannelDialog(new URLSearchParams("channel=%20"))).toBeNull();
  });

  it("round-trips through search params", () => {
    for (const target of [{ mode: "edit", id: "x" }, { mode: "connect", kind: "email" }] as const) {
      expect(parseChannelDialog(new URLSearchParams(channelDialogParams(target)))).toEqual(target);
    }
    expect(channelDialogParams(null)).toEqual({});
  });
});
