import { request } from "@/shared/api/client";
import { requestForCurrentIdentity } from "./identityRequest";
import type { Role, Session } from "./api";

const invitationLinkKey = "inquiry.invitation-link";

export interface InvitationPreview {
	workspace_id: string;
	workspace_name: string;
  role: Role;
  expires_at: string;
}

export function previewInvitation(token: string): Promise<InvitationPreview> {
  return request<InvitationPreview>("/invitations/preview", { method: "POST", body: { token } });
}

/** Joins the signed-in user to the invitation's workspace. */
export function acceptInvitation(token: string): Promise<Session> {
  return requestForCurrentIdentity<Session>("/invitations/accept", { method: "POST", body: { token } });
}

/**
 * Reads the invite token from the URL fragment and removes it from the address
 * bar, so it is not left visible or kept in shared screenshots.
 */
export function takeInvitationToken(location: Location, history: History): string {
	let fragment = location.hash.replace(/^#/, "");
	try {
		fragment = decodeURIComponent(fragment);
	} catch {
		return "";
	}
	fragment = fragment.trim();
	const saved = sessionStorage.getItem(invitationLinkKey) ?? "";
	const fromRedirect = new URLSearchParams(location.search).get("invite")?.trim() ?? "";
	const candidate = fragment.startsWith("access_token=") ? fromRedirect || saved : fragment || fromRedirect || saved;
	const token = candidate.length <= 4096 ? candidate : "";
	if (token) {
		sessionStorage.setItem(invitationLinkKey, token);
		history.replaceState(history.state, "", location.pathname);
	}
	return token;
}
