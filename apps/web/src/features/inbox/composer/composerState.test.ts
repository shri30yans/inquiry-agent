import { describe, expect, it } from "vitest";
import type { WhatsAppTemplate } from "@/features/templates/api";
import type { AssistantDraft } from "../api";
import { buildReplyRequest, composerProblem, composerReducer, defaultReplySubject, emptyComposer } from "./composerState";

const template: WhatsAppTemplate = {
  id: "t1",
  account_id: "a1",
  account_name: "Support",
  account_address: "+100",
  label: "Order update",
  provider_template_name: "order_update",
  language: "en",
  body_parameter_count: 2,
};

const draft: AssistantDraft = {
  id: "d1",
  body_text: "Thanks for writing in.",
  category: null,
  confidence: 0.8,
  rationale: "",
  unanswered_questions: null,
  knowledge_context: null,
  created_at: "2026-01-01T00:00:00Z",
};

describe("composerReducer", () => {
  it("loads a draft and remembers it for attribution", () => {
    const state = composerReducer(emptyComposer, { type: "useDraft", draft });
    expect(state.body).toBe(draft.body_text);
    expect(state.draftId).toBe("d1");
  });

  it("keeps the draft attribution while the body is edited", () => {
    const loaded = composerReducer(emptyComposer, { type: "useDraft", draft });
    expect(composerReducer(loaded, { type: "setBody", body: "Edited" }).draftId).toBe("d1");
  });

  it("drops the draft when a WhatsApp template is chosen and sizes its variables", () => {
    const loaded = composerReducer(emptyComposer, { type: "useDraft", draft });
    const state = composerReducer(loaded, { type: "selectWhatsAppTemplate", template });
    expect(state.draftId).toBe("");
    expect(state.templateParameters).toEqual(["", ""]);
  });

  it("replaces subject and body with a saved email reply", () => {
    const loaded = composerReducer(emptyComposer, { type: "useDraft", draft });
    const state = composerReducer(loaded, { type: "useEmailTemplate", template: { id: "e1", label: "Hi", subject: "Hello", body_text: "Body" } });
    expect(state).toMatchObject({ subject: "Hello", body: "Body", draftId: "", emailTemplateId: "e1" });
  });

  it("clears everything after sending", () => {
    const state = composerReducer({ ...emptyComposer, body: "x", attachments: [{ id: "f", filename: "a", content_type: "", size_bytes: 1 }] }, { type: "sent" });
    expect(state).toEqual(emptyComposer);
  });
});

describe("composerProblem", () => {
  it("requires text for a free-text reply", () => {
    expect(composerProblem({ ...emptyComposer, body: "  " })).toMatch(/write a reply/i);
    expect(composerProblem({ ...emptyComposer, body: "Hi" })).toBeNull();
  });

  it("requires every template variable", () => {
    const state = composerReducer(emptyComposer, { type: "selectWhatsAppTemplate", template });
    expect(composerProblem(state)).toMatch(/template variable/i);
    const filled = composerReducer(composerReducer(state, { type: "setTemplateParameter", index: 0, value: "A" }), { type: "setTemplateParameter", index: 1, value: "B" });
    expect(composerProblem(filled)).toBeNull();
  });
});

describe("buildReplyRequest", () => {
  it("sends a template without text, draft or attachments", () => {
    const state = { ...composerReducer(emptyComposer, { type: "selectWhatsAppTemplate", template }), body: "ignored", templateParameters: [" A ", "B"] };
    expect(buildReplyRequest(state, "whatsapp")).toEqual({
      body: "",
      subject: "",
      draft_id: "",
      template_id: "t1",
      template_parameters: ["A", "B"],
      attachment_ids: [],
    });
  });

  it("sends email text with subject, draft and staged attachments", () => {
    const state = { ...emptyComposer, body: " Hello ", subject: " Re: Order ", draftId: "d1", attachments: [{ id: "f1", filename: "a.pdf", content_type: "application/pdf", size_bytes: 10 }] };
    expect(buildReplyRequest(state, "email")).toEqual({
      body: "Hello",
      subject: "Re: Order",
      draft_id: "d1",
      template_id: "",
      template_parameters: [],
      attachment_ids: ["f1"],
    });
  });

  it("never sends a subject or attachments on WhatsApp", () => {
    const state = { ...emptyComposer, body: "Hi", subject: "x", attachments: [{ id: "f1", filename: "a", content_type: "", size_bytes: 1 }] };
    expect(buildReplyRequest(state, "whatsapp")).toMatchObject({ subject: "", attachment_ids: [] });
  });

  it("sends website replies as text only, preserving assistant draft attribution", () => {
    const state = { ...emptyComposer, body: " Hello visitor ", subject: "ignored", draftId: "d1", attachments: [{ id: "f1", filename: "a", content_type: "", size_bytes: 1 }] };
    expect(buildReplyRequest(state, "website")).toEqual({ body: "Hello visitor", draft_id: "d1" });
  });
});

describe("defaultReplySubject", () => {
  it("prefixes Re: once", () => {
    expect(defaultReplySubject("Order")).toBe("Re: Order");
    expect(defaultReplySubject("RE: Order")).toBe("RE: Order");
    expect(defaultReplySubject("")).toBe("");
  });
});
