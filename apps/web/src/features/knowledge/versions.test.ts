import { describe, expect, it } from "vitest";
import { knowledgeItem } from "./fixtures";
import { canStartVersion, versionContext } from "./versions";

describe("knowledge versions", () => {
  const v1 = knowledgeItem({ id: "v1", status: "published" });
  const v2 = knowledgeItem({ id: "v2", version: 2, supersedes_id: "v1", status: "draft" });

  it("links a draft to the version it replaces", () => {
    const context = versionContext([v2, v1], v2);
    expect(context.previous?.id).toBe("v1");
    expect(context.published?.id).toBe("v1");
    expect(canStartVersion(v2, context)).toBe(false);
  });

  it("allows one new version per item", () => {
    expect(canStartVersion(v1, versionContext([v1], v1))).toBe(true);
    expect(canStartVersion(v1, versionContext([v2, v1], v1))).toBe(false);
  });
});
