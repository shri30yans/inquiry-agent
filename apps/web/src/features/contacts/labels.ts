import type { Tone } from "@/shared/ui/Badge";
import type { ConversationChannel, ConversationStatus, IdentityKind, IdentityVerifier } from "./api";

export const IDENTITY_KIND: Record<IdentityKind, string> = {
  email: "Email",
  phone: "Phone",
  provider_id: "Provider ID",
  handle: "Handle",
};

export const IDENTITY_VERIFIER: Record<IdentityVerifier, string> = {
  user: "Added by a teammate",
  provider: "Confirmed by the channel provider",
  system: "Detected from a message",
};

export const CHANNEL: Record<ConversationChannel, string> = {
  email: "Email",
  whatsapp: "WhatsApp",
  website: "Website",
};

export const STATUS: Record<ConversationStatus, { label: string; tone: Tone }> = {
  open: { label: "Open", tone: "info" },
  waiting_customer: { label: "Waiting on customer", tone: "neutral" },
  pending_approval: { label: "Pending approval", tone: "warning" },
  needs_attention: { label: "Needs attention", tone: "warning" },
  resolved: { label: "Resolved", tone: "success" },
  archived: { label: "Archived", tone: "neutral" },
};
