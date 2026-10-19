import type { EmailChannelInput, EmailDirection } from "@/features/channels/api";
import { toEmailInput, type EmailDraft } from "@/features/channels/emailForm";
import type { SetupRequest } from "./setup";
import type { StarterAgent } from "./starter";

/** Builds the per-direction mailbox requests from the form, using the channel form's own mapping. */
export function buildSetupRequest(draft: EmailDraft, agent: StarterAgent): SetupRequest {
  return { email: (direction: EmailDirection): EmailChannelInput => toEmailInput(draft, direction), agent };
}
