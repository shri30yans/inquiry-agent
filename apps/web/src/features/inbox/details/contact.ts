import type { ConversationMessage } from "../api";

export interface ConversationContact {
  name: string;
  /** Email address or phone number; empty when the messages do not carry one. */
  address: string;
}

/**
 * The customer on a conversation, read from its messages: the first inbound
 * sender, or the first outbound recipient when the business wrote first.
 */
export function conversationContact(messages: readonly ConversationMessage[]): ConversationContact | null {
  const inbound = messages.find((message) => message.direction === "inbound");
  if (inbound) return { name: inbound.from_name || inbound.from || "Customer", address: inbound.from };
  const recipient = messages.find((message) => message.direction === "outbound" && message.to?.length)?.to?.[0];
  return recipient ? { name: recipient, address: recipient } : null;
}
