import type { EmailReplyTemplate, WhatsAppTemplate } from "@/features/templates/api";
import type { ChannelKind } from "@/features/channels/api";
import type { AssistantDraft, ReplyContent, StagedAttachment } from "../api";

/** Server limit for one template variable. */
export const TEMPLATE_PARAMETER_MAX_LENGTH = 1024;

/**
 * The reply being written for one conversation. Free text and a WhatsApp
 * template are mutually exclusive: the API rejects a template send that also
 * carries text or an assistant draft.
 */
export interface ComposerState {
  body: string;
  /** Email only. Blank lets the server reply with "Re: <conversation subject>". */
  subject: string;
  /** Set while the body came from an assistant draft, so the send is attributed to it. */
  draftId: string;
  /** The saved email reply last inserted, shown in its picker. */
  emailTemplateId: string;
  /** WhatsApp only: the approved template being sent instead of free text. */
  template: WhatsAppTemplate | null;
  templateParameters: string[];
  /** Email only: files uploaded and staged for this reply. */
  attachments: StagedAttachment[];
}

export const emptyComposer: ComposerState = {
  body: "",
  subject: "",
  draftId: "",
  emailTemplateId: "",
  template: null,
  templateParameters: [],
  attachments: [],
};

export type ComposerAction =
  | { type: "setBody"; body: string }
  | { type: "setSubject"; subject: string }
  | { type: "useDraft"; draft: AssistantDraft }
  | { type: "useEmailTemplate"; template: EmailReplyTemplate }
  | { type: "selectWhatsAppTemplate"; template: WhatsAppTemplate | null }
  | { type: "setTemplateParameter"; index: number; value: string }
  | { type: "addAttachment"; attachment: StagedAttachment }
  | { type: "removeAttachment"; id: string }
  | { type: "sent" };

export function composerReducer(state: ComposerState, action: ComposerAction): ComposerState {
  switch (action.type) {
    case "setBody":
      return { ...state, body: action.body };
    case "setSubject":
      return { ...state, subject: action.subject };
    case "useDraft":
      return { ...state, body: action.draft.body_text, draftId: action.draft.id, emailTemplateId: "", template: null, templateParameters: [] };
    case "useEmailTemplate":
      return { ...state, subject: action.template.subject, body: action.template.body_text, draftId: "", emailTemplateId: action.template.id };
    case "selectWhatsAppTemplate":
      return action.template
        ? { ...state, template: action.template, templateParameters: Array.from({ length: action.template.body_parameter_count }, () => ""), draftId: "" }
        : { ...state, template: null, templateParameters: [] };
    case "setTemplateParameter":
      return { ...state, templateParameters: state.templateParameters.map((value, index) => (index === action.index ? action.value : value)) };
    case "addAttachment":
      return { ...state, attachments: [...state.attachments, action.attachment] };
    case "removeAttachment":
      return { ...state, attachments: state.attachments.filter((attachment) => attachment.id !== action.id) };
    case "sent":
      return emptyComposer;
  }
}

/** Returns the reason the reply cannot be sent yet, or null when it is ready. */
export function composerProblem(state: ComposerState): string | null {
  if (state.template) {
    return state.templateParameters.some((value) => !value.trim()) ? "Fill in every template variable." : null;
  }
  return state.body.trim() ? null : "Write a reply before sending.";
}

/** The POST /conversations/:id/reply body for the composer's current mode. */
export function buildReplyRequest(state: ComposerState, channel: ChannelKind): ReplyContent {
  if (channel === "website") {
    return { body: state.body.trim(), ...(state.draftId ? { draft_id: state.draftId } : {}) };
  }
  if (channel === "whatsapp" && state.template) {
    return {
      body: "",
      subject: "",
      draft_id: "",
      template_id: state.template.id,
      template_parameters: state.templateParameters.map((value) => value.trim()),
      attachment_ids: [],
    };
  }
  return {
    body: state.body.trim(),
    subject: channel === "email" ? state.subject.trim() : "",
    draft_id: state.draftId,
    template_id: "",
    template_parameters: [],
    attachment_ids: channel === "email" ? state.attachments.map((attachment) => attachment.id) : [],
  };
}

/** The subject the server uses when the subject field is left blank. */
export function defaultReplySubject(conversationSubject: string): string {
  const subject = conversationSubject.trim();
  if (!subject) return "";
  return /^re:/i.test(subject) ? subject : `Re: ${subject}`;
}
