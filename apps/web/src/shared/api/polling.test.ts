import { describe, expect, it } from "vitest";
import { visibleStatusPolling } from "./polling";

describe("visible status polling", () => {
  it("refreshes no faster than every 30 seconds and pauses in background tabs", () => {
    expect(visibleStatusPolling).toEqual({
      refetchInterval: 30_000,
      refetchIntervalInBackground: false,
    });
  });
});
