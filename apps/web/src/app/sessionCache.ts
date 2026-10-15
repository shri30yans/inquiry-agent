import type { QueryClient } from "@tanstack/react-query";
import { invalidateSessionHydrations, sessionKey } from "@/features/session/api";

/** Cancels active reads and removes cached data tied to the signed-in user. */
export function clearUserCache(client: QueryClient): void {
  void client.cancelQueries();
  client.removeQueries({ predicate: (query) => query.queryKey[0] !== sessionKey[0] });
  client.getMutationCache().clear();
}

/**
 * Tracks Supabase's current identity and drops user data when that identity
 * changes. Call this outside the auth callback's lock (for example, in a
 * queued microtask).
 */
export function createAuthCacheHandler(client: QueryClient) {
  let activeUserId: string | null = null;

  return (event: string, nextUserId?: string | null): void => {
    if (event === "SIGNED_OUT") {
      invalidateSessionHydrations();
      activeUserId = null;
      clearUserCache(client);
      client.setQueryData(sessionKey, null);
      return;
    }

    let identityChanged = false;
    if (nextUserId) {
      identityChanged = activeUserId !== null && activeUserId !== nextUserId;
      activeUserId = nextUserId;
    }

    if (identityChanged) {
      invalidateSessionHydrations();
      clearUserCache(client);
      // Force any active route guard to resolve the new user's memberships.
      client.setQueryData(sessionKey, null);
    }

    if (identityChanged || event === "SIGNED_IN" || event === "PASSWORD_RECOVERY" || event === "USER_UPDATED") {
      void client.invalidateQueries({ queryKey: sessionKey });
    }
  };
}
