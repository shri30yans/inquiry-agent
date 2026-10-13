import { describe, expect, it } from "vitest";
import { toEmailReplyInput, validateEmailReply } from "./emailReplyForm";

describe("validateEmailReply", () => {
  it("accepts a name and body without a subject", () => {
    expect(validateEmailReply({ label: "Hours", subject: "", body_text: "9 to 5" })).toEqual({});
  });

  it("requires a name and reply text", () => {
    expect(Object.keys(validateEmailReply({ label: " ", subject: "", body_text: "\n" })).sort()).toEqual(["body_text", "label"]);
  });

  it("counts characters, not bytes, like the server", () => {
    expect(validateEmailReply({ label: "é".repeat(120), subject: "", body_text: "x" })).toEqual({});
    expect(validateEmailReply({ label: "x".repeat(121), subject: "s".repeat(999), body_text: "b".repeat(10001) })).toMatchObject({
      label: expect.any(String) as string,
      subject: expect.any(String) as string,
      body_text: expect.any(String) as string,
    });
  });

  it("trims the name and subject but keeps the body as written", () => {
    expect(toEmailReplyInput({ label: " Hours ", subject: " Re ", body_text: "  Hi\n" })).toEqual({ label: "Hours", subject: "Re", body_text: "  Hi\n" });
  });
});
