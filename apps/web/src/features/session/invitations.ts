import { request } from "@/shared/api/client";
import type { Role, Session } from "./api";

export interface InvitationPreview {
  workspace_name: string;
  role: Role;
  expires_at: string;
}

export function previewInvitation(token: string): Promise<InvitationPreview> {
  return request<InvitationPreview>("/invitations/preview", { method: "POST", body: { token } });
}

/** Joins the signed-in user to the invitation's workspace. */
export function acceptInvitation(token: string): Promise<Session> {
  return request<Session>("/invitations/accept", { method: "POST", body: { token } });
}

/** Creates an account for a new teammate and joins them in one step. */
export function signupWithInvitation(input: { token: string; name: string; email: string; password: string }): Promise<Session> {
  return request<Session>("/invitations/signup", { method: "POST", body: input });
}

/**
 * Reads the invite token from the URL fragment and removes it from the address
 * bar, so it is not left visible or kept in shared screenshots.
 */
export function takeInvitationToken(location: Location, history: History): string {
  const token = decodeURIComponent(location.hash.replace(/^#/, "")).trim();
  if (token) history.replaceState(history.state, "", location.pathname + location.search);
  return token;
}
