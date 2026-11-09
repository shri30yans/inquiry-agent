import type { Channel } from "@/shared/api/channelTypes";
import type { WhatsAppChannelInput } from "./api";

export interface WhatsAppDraft {
  address: string;
  name: string;
  phoneNumberId: string;
  wabaId: string;
  /** Never prefilled; blank keeps the saved token when editing. */
  accessToken: string;
}

export type WhatsAppFieldErrors = Partial<Record<"address" | "phoneNumberId" | "accessToken", string>>;

export function whatsAppDraftFrom(channel: Channel | undefined): WhatsAppDraft {
  const settings = channel?.settings && "phone_number_id" in channel.settings ? channel.settings : undefined;
  return {
    address: channel?.address ?? "",
    name: channel?.name ?? "",
    phoneNumberId: settings?.phone_number_id ?? "",
    wabaId: settings?.waba_id ?? "",
    accessToken: "",
  };
}

export function validateWhatsApp(draft: WhatsAppDraft, tokenRequired: boolean): WhatsAppFieldErrors {
  const errors: WhatsAppFieldErrors = {};
  if (!draft.address.trim()) errors.address = "Enter the business phone number, like +14155552671.";
  if (!/^\d+$/.test(draft.phoneNumberId.trim())) errors.phoneNumberId = "Enter the numeric Phone Number ID from Meta.";
  if (tokenRequired && !draft.accessToken.trim()) errors.accessToken = "Enter the access token.";
  return errors;
}

/**
 * Builds the save request. Settings the form does not edit (operator
 * overrides such as api_version) are carried over so saving never drops them.
 */
export function toWhatsAppInput(draft: WhatsAppDraft, existing: Channel | undefined): WhatsAppChannelInput {
  return {
    address: draft.address.trim(),
    name: draft.name.trim(),
    settings: { ...existing?.settings, phone_number_id: draft.phoneNumberId.trim(), waba_id: draft.wabaId.trim() },
    credentials: { whatsapp_access_token: draft.accessToken.trim() },
  };
}
