import { ApiError, request } from "@/shared/api/client";
import { currentProviderIdentity, requireProvider, signOutLocal } from "./provider";
import { clearPendingInvite, discardLegacyWorkspaceSignup, takePendingInvite } from "./pendingInvite";
import type { Session } from "./api";

interface HydrationEntry {
  promise: Promise<Session | null>;
}

const hydrations = new Map<string, HydrationEntry>();
let authEpoch = 0;

/** Reads one provider identity and ensures its account session exactly once per tab. */
export async function fetchSession(): Promise<Session | null> {
  requireProvider();
  const identity = await currentProviderIdentity();
  if (!identity) return null;
  const existing = hydrations.get(identity.id);
  if (existing) return existing.promise;

  const startedAtEpoch = authEpoch;
  const entry: HydrationEntry = { promise: Promise.resolve(null) };
  const hydration = Promise.resolve().then(() => resolveHydration(
    identity.id,
    identity.email,
    startedAtEpoch,
    entry,
  ));
  entry.promise = hydration;
  hydrations.set(identity.id, entry);
  return hydration;
}

async function resolveHydration(
  userId: string,
  email: string | undefined,
  startedAtEpoch: number,
  entry: HydrationEntry,
): Promise<Session | null> {
  let retryForCurrentIdentity: boolean;
  try {
    return await hydrateSession(userId, email, startedAtEpoch);
  } catch (cause) {
    const latest = await currentProviderIdentity();
    if (startedAtEpoch !== authEpoch || latest?.id !== userId) {
      retryForCurrentIdentity = Boolean(latest);
    } else if (cause instanceof SessionIdentityChangedError) {
      retryForCurrentIdentity = Boolean(latest);
    } else if (cause instanceof ApiError && cause.isUnauthorized) {
      await signOutLocal();
      return null;
    } else {
      throw cause;
    }
  } finally {
    if (hydrations.get(userId) === entry) hydrations.delete(userId);
  }
  return retryForCurrentIdentity ? fetchSession() : null;
}

async function hydrateSession(userId: string, email: string | undefined, startedAtEpoch: number): Promise<Session> {
  discardLegacyWorkspaceSignup();
  const inviteToken = takePendingInvite(userId, email);
  if (inviteToken) {
    await request("/invitations/accept", {
      method: "POST",
      body: { token: inviteToken },
      expectedUserId: userId,
    });
    const current = await currentProviderIdentity();
    if (startedAtEpoch !== authEpoch || current?.id !== userId) throw new SessionIdentityChangedError();
    clearPendingInvite({ token: inviteToken, userId });
  }

  const session = await request<Session>("/account/session", {
    method: "POST",
    body: {},
    expectedUserId: userId,
  });
  const latest = await currentProviderIdentity();
  if (startedAtEpoch !== authEpoch || !latest || latest.id !== userId) throw new SessionIdentityChangedError();
  return session;
}

class SessionIdentityChangedError extends Error {
  constructor() {
    super("Your sign-in changed while the account was loading. Please try again.");
    this.name = "SessionIdentityChangedError";
  }
}

/** Fences old responses and clears one-shot intent on sign-out or identity switch. */
export function invalidateSessionHydrations(): void {
  authEpoch += 1;
  hydrations.clear();
  clearPendingInvite();
}
