import type { ConversationMessage } from "../api";

const BLOCKS = "p, div, br, li, tr, h1, h2, h3, h4, h5, h6, blockquote";

/**
 * Readable text for a message. HTML-only email is parsed into an inert
 * document (scripts never run, nothing is rendered or fetched) and reduced to
 * its text, keeping line breaks between blocks.
 */
export function messageText(message: Pick<ConversationMessage, "body_text" | "body_html">): string {
  if (message.body_text.trim()) return message.body_text;
  if (!message.body_html) return "";
  const doc = new DOMParser().parseFromString(message.body_html, "text/html");
  doc.querySelectorAll("script, style, template").forEach((element) => {
    element.remove();
  });
  doc.querySelectorAll(BLOCKS).forEach((element) => {
    element.after(doc.createTextNode("\n"));
  });
  return doc.body.textContent.replace(/\n{3,}/g, "\n\n").trim();
}
