import {
  requestPasswordReset as requestProviderPasswordReset,
  resendSignupConfirmation as resendProviderConfirmation,
  signInWithPassword,
  signOutLocal,
  signUpWithEmail,
  updateProviderPassword,
} from "./provider";
import { fetchSession } from "./sessionHydration";
import { pendingInviteKey, savePendingInvite } from "./pendingInvite";
import { requestForCurrentIdentity } from "./identityRequest";

export { fetchSession, invalidateSessionHydrations } from "./sessionHydration";
export { pendingInviteKey } from "./pendingInvite";

export type Role = "owner" | "admin" | "agent";

export interface Workspace {
  id: string;
  name: string;
  role: Role;
}

export interface Session {
  user: { id: string; name: string; email?: string };
  account: { id: string; name: string; role: Role };
  /** Legacy workspace membership data consumed by existing tenant routes. */
  workspaces: Workspace[];
}

export interface SignupInput {
  name: string;
  email: string;
  password: string;
}

export type SignupResult =
  | { kind: "signed-in"; session: Session }
  | { kind: "confirmation-requested" };

export const sessionKey = ["session"] as const;

export async function login(email: string, password: string): Promise<Session> {
  await signInWithPassword(email, password);
  const session = await fetchSession();
  if (!session) throw new Error("Sign-in did not create a session. Please sign in again.");
  return session;
}

export function selectAccount(accountId: string): Promise<Session> {
  return requestForCurrentIdentity<Session>("/account/select", {
    method: "POST",
    body: { account_id: accountId },
  });
}

/** Creates the provider identity; app account creation happens during session hydration. */
export async function signup(input: SignupInput): Promise<SignupResult> {
  const hasSession = await signUpWithEmail({
    ...input,
    redirectTo: `${window.location.origin}/app/login`,
  });
  if (!hasSession) return { kind: "confirmation-requested" };
  const session = await fetchSession();
  if (!session) throw new Error("Sign-up did not create a session. Please sign in.");
  return { kind: "signed-in", session };
}

export async function signupWithInvitation(input: { token: string; name: string; email: string; password: string }): Promise<Session | null> {
  savePendingInvite(input.token, input.email);
  let hasSession: boolean;
  try {
    hasSession = await signUpWithEmail({
      name: input.name,
      email: input.email,
      password: input.password,
      redirectTo: `${window.location.origin}/app/join?invite=${encodeURIComponent(input.token)}`,
    });
  } catch (error) {
    sessionStorage.removeItem(pendingInviteKey);
    throw error;
  }
  if (!hasSession) return null;
  return fetchSession();
}

export async function loginAndJoin(token: string, email: string, password: string): Promise<Session> {
  savePendingInvite(token, email);
  try {
    return await login(email, password);
  } catch (error) {
    sessionStorage.removeItem(pendingInviteKey);
    throw error;
  }
}

/** Sends a non-enumerating Supabase password recovery email. */
export async function requestPasswordReset(email: string): Promise<void> {
  await requestProviderPasswordReset(email, `${window.location.origin}/app/reset-password`);
}

/** Resends a signup confirmation after Supabase returned without a session. */
export async function resendSignupConfirmation(email: string, returnPath: "/app/login" | "/app/join", invitationToken?: string): Promise<void> {
  await resendProviderConfirmation(email, `${window.location.origin}${returnPath}${invitationToken ? `?invite=${encodeURIComponent(invitationToken)}` : ""}`);
}

/** Updates the password using the short-lived session from the recovery link. */
export async function updatePassword(password: string): Promise<void> {
  await updateProviderPassword(password);
}

export async function logout(): Promise<void> {
  await signOutLocal();
}

/** Admins and owners configure the workspace; agents work in it. */
export function canManage(role: Role): boolean {
  return role === "owner" || role === "admin";
}

/** Keep human access roles distinct from optional AI agents. */
export const roleLabels: Record<Role, string> = { owner: "Owner", admin: "Admin", agent: "Teammate" };
