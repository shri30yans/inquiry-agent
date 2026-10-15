export const pendingInviteKey = "inquiry.pending-invite";

const lifetimeMs = 24 * 60 * 60 * 1000;
const maxTokenLength = 4096;

interface PendingInvite {
  version: 1;
  token: string;
  email: string;
  createdAt: number;
  userId?: string;
}

export function savePendingInvite(token: string, email: string): void {
  const normalizedEmail = normalizeEmail(email);
  if (!token || token.length > maxTokenLength || !normalizedEmail || normalizedEmail.length > 320) {
    throw new Error("This invitation link is invalid. Ask the person who invited you for a new link.");
  }
  const pending: PendingInvite = { version: 1, token, email: normalizedEmail, createdAt: Date.now() };
  sessionStorage.setItem(pendingInviteKey, JSON.stringify(pending));
}

/** Returns an invite only to the email and provider identity that started the action. */
export function takePendingInvite(userId: string, email?: string): string | undefined {
  const raw = sessionStorage.getItem(pendingInviteKey);
  if (!raw) return undefined;
  try {
    const value: unknown = JSON.parse(raw);
    if (!value || typeof value !== "object") throw new Error("Invalid invite state");
    const candidate = value as Partial<PendingInvite>;
    if (
      candidate.version !== 1 || typeof candidate.token !== "string" || candidate.token.length === 0 ||
      candidate.token.length > maxTokenLength || typeof candidate.email !== "string" ||
      typeof candidate.createdAt !== "number" || Date.now() - candidate.createdAt > lifetimeMs ||
      candidate.createdAt > Date.now() || (candidate.userId !== undefined && typeof candidate.userId !== "string")
    ) throw new Error("Expired or invalid invite state");

    const expectedEmail = normalizeEmail(email);
    const inviteEmail = normalizeEmail(candidate.email);
    if (!expectedEmail || inviteEmail !== expectedEmail || (candidate.userId && candidate.userId !== userId)) {
      clearPendingInvite();
      return undefined;
    }
    sessionStorage.setItem(pendingInviteKey, JSON.stringify({ ...candidate, version: 1, userId }));
    return candidate.token;
  } catch {
    clearPendingInvite();
    return undefined;
  }
}

export function clearPendingInvite(expected?: { token: string; userId: string }): void {
  if (typeof sessionStorage === "undefined") return;
  if (expected) {
    const raw = sessionStorage.getItem(pendingInviteKey);
    if (!raw) return;
    try {
      const current = JSON.parse(raw) as Partial<PendingInvite>;
      if (current.token !== expected.token || current.userId !== expected.userId) return;
    } catch {
      return;
    }
  }
  sessionStorage.removeItem(pendingInviteKey);
}

/** Removes payloads and query fields left by the retired workspace signup flow. */
export function discardLegacyWorkspaceSignup(): void {
  localStorage.removeItem("inquiry.pending-workspace");
  const params = new URLSearchParams(window.location.search);
  if (params.has("signup_name") || params.has("signup_organization")) {
    window.history.replaceState(window.history.state, "", window.location.pathname);
  }
}

function normalizeEmail(email?: string): string {
  return (email ?? "").trim().toLocaleLowerCase("en-US");
}
