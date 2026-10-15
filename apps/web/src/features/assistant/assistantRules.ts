/** The server limit, measured in bytes of UTF-8 as Go's len() does. */
export const INSTRUCTIONS_LIMIT = 4000;
/** The database limit counts Unicode code points. */
export const HANDOFF_MESSAGE_LIMIT = 500;

const encoder = new TextEncoder();

export function instructionsSize(value: string): number {
  return encoder.encode(value).length;
}

export function validateInstructions(value: string): string | undefined {
  return instructionsSize(value) > INSTRUCTIONS_LIMIT ? `Instructions must be at most ${INSTRUCTIONS_LIMIT} characters.` : undefined;
}

export function validateHandoffMessage(value: string): string | undefined {
  const trimmed = value.trim();
  if (trimmed.length === 0) return "Enter a handoff message.";
  return Array.from(trimmed).length > HANDOFF_MESSAGE_LIMIT
    ? `Handoff messages must be at most ${HANDOFF_MESSAGE_LIMIT} characters.`
    : undefined;
}
