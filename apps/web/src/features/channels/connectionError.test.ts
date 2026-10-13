import { describe, expect, it } from "vitest";
import { describeConnectionFailure } from "./connectionError";
import { syncOutcome } from "./SyncButton";

describe("describeConnectionFailure", () => {
  it("turns a classified problem into a remedy and keeps the detail", () => {
    const failure = describeConnectionFailure("email: invalid_credentials: authentication failed for imap.example.com");
    expect(failure.remedy).toMatch(/app password/);
    expect(failure.detail).toBe("authentication failed for imap.example.com");
  });

  it("explains WhatsApp failures too", () => {
    const failure = describeConnectionFailure("messaging: invalid_credentials: the [redacted] the access token (HTTP 401).");
    expect(failure.remedy).toMatch(/Meta rejected the access token/);
    expect(failure.detail).toBe("the [redacted] the access token (HTTP 401).");
  });

  it("passes other messages through unchanged", () => {
    expect(describeConnectionFailure("address is required")).toEqual({ remedy: "address is required", detail: "" });
    expect(describeConnectionFailure("email: something_new: x")).toEqual({ remedy: "email: something_new: x", detail: "" });
  });
});

describe("syncOutcome", () => {
  it("says how many new messages arrived", () => {
    expect(syncOutcome({ fetched: 3, created: 0, duplicates: 3 })).toBe("Synced: no new messages");
    expect(syncOutcome({ fetched: 1, created: 1, duplicates: 0 })).toBe("Synced 1 new message");
    expect(syncOutcome({ fetched: 4, created: 2, duplicates: 2 })).toBe("Synced 2 new messages");
  });
});
