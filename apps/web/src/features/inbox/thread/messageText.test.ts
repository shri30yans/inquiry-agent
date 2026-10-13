import { describe, expect, it } from "vitest";
import { messageText } from "./messageText";

describe("messageText", () => {
  it("prefers the plain-text body", () => {
    expect(messageText({ body_text: "Hello", body_html: "<p>Other</p>" })).toBe("Hello");
  });

  it("reduces HTML-only email to its text, dropping scripts and styles", () => {
    const html = "<style>p{}</style><p>Hi <b>there</b></p><p>Second line</p><script>alert(1)</script>";
    expect(messageText({ body_text: "", body_html: html })).toBe("Hi there\nSecond line");
  });

  it("returns empty text when there is no content", () => {
    expect(messageText({ body_text: "  ", body_html: null })).toBe("");
  });
});
