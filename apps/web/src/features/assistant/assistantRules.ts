import type { AssistantSettings } from "./api";

/** The server limit, measured in bytes of UTF-8 as Go's len() does. */
export const INSTRUCTIONS_LIMIT = 4000;

const encoder = new TextEncoder();

export function instructionsSize(value: string): number {
  return encoder.encode(value).length;
}

export function validateInstructions(value: string): string | undefined {
  return instructionsSize(value) > INSTRUCTIONS_LIMIT ? `Instructions must be at most ${INSTRUCTIONS_LIMIT} characters.` : undefined;
}

/**
 * Drafting can be switched on only when the server has a model key. It can
 * always be switched off, even if the key was removed after it was enabled.
 */
export function canToggleDrafts(settings: AssistantSettings, enabled: boolean): boolean {
  return Boolean(settings.can_manage) && (settings.configured || enabled);
}

export function assistantStatus(settings: AssistantSettings): string {
  if (!settings.configured) {
    return "Reply drafts are unavailable until the server operator sets OPENAI_API_KEY.";
  }
  return settings.enabled ? "Drafting is on for new inbound messages." : "Drafting is off.";
}
