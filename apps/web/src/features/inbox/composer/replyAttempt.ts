import type { ReplyContent } from "../api";

/** One submission of a reply, identified to the server by its request id. */
export interface ReplyAttempt {
  requestId: string;
  fingerprint: string;
}

/**
 * Chooses the request id for sending `content` to a conversation. The previous
 * id is reused only when the very same reply is retried after its outcome was
 * never received, so the server returns the original outcome instead of
 * messaging the customer twice. Any change to the reply is a new attempt.
 */
export function attemptFor(previous: ReplyAttempt | null, conversationId: string, content: ReplyContent, newId: () => string): ReplyAttempt {
  const fingerprint = JSON.stringify([conversationId, content]);
  if (previous?.fingerprint === fingerprint) return previous;
  return { requestId: newId(), fingerprint };
}
