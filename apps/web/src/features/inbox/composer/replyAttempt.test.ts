import { describe, expect, it } from "vitest";
import type { ReplyContent } from "../api";
import { attemptFor } from "./replyAttempt";

const content: ReplyContent = { body: "Yes, it is available.", subject: "", draft_id: "", template_id: "", template_parameters: [], attachment_ids: [] };

function ids(...values: string[]) {
  return () => values.shift() ?? "unexpected";
}

describe("attemptFor", () => {
  it("starts a new attempt when there is none", () => {
    expect(attemptFor(null, "c1", content, ids("r1")).requestId).toBe("r1");
  });

  it("reuses the request id for an identical retry", () => {
    const first = attemptFor(null, "c1", content, ids("r1"));
    expect(attemptFor(first, "c1", { ...content }, ids("r2")).requestId).toBe("r1");
  });

  it("starts a new attempt when the reply changed", () => {
    const first = attemptFor(null, "c1", content, ids("r1"));
    expect(attemptFor(first, "c1", { ...content, body: "Edited" }, ids("r2")).requestId).toBe("r2");
  });

  it("starts a new attempt for a different conversation", () => {
    const first = attemptFor(null, "c1", content, ids("r1"));
    expect(attemptFor(first, "c2", content, ids("r2")).requestId).toBe("r2");
  });
});
