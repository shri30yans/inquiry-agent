import { describe, expect, it } from "vitest";
import type { ConversationMessage } from "../api";
import { conversationContact } from "./contact";

function message(overrides: Partial<ConversationMessage>): ConversationMessage {
  return {
    id: "m",
    direction: "inbound",
    channel: "email",
    from_name: "",
    from: "",
    to: null,
    subject: "",
    body_text: "",
    body_html: null,
    template_name: null,
    delivery_status: null,
    reconcile_required: false,
    attachments: null,
    sent_at: "2026-01-01T00:00:00Z",
    ai_generated: false,
    ...overrides,
  };
}

describe("conversationContact", () => {
  it("uses the first inbound sender", () => {
    const messages = [message({ direction: "outbound", to: ["x@y.z"] }), message({ from_name: "Ada", from: "ada@example.com" })];
    expect(conversationContact(messages)).toEqual({ name: "Ada", address: "ada@example.com" });
  });

  it("falls back to the address when the sender has no name", () => {
    expect(conversationContact([message({ from: "+4412345" })])).toEqual({ name: "+4412345", address: "+4412345" });
  });

  it("uses the first outbound recipient when the customer has not written", () => {
    expect(conversationContact([message({ direction: "outbound", to: ["bo@example.com"] })])).toEqual({ name: "bo@example.com", address: "bo@example.com" });
  });

  it("returns null without messages", () => {
    expect(conversationContact([])).toBeNull();
  });
});
