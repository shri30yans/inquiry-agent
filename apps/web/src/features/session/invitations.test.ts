import { beforeEach, describe, expect, it, vi } from "vitest";
import { takeInvitationToken } from "./invitations";

function fakeLocation(hash: string): Location {
  return { hash, pathname: "/app/join", search: "" } as Location;
}

function fakeHistory() {
  const replaceState = vi.fn();
  return { replaceState, history: { state: null, replaceState } as unknown as History };
}

describe("takeInvitationToken", () => {
  beforeEach(() => {
    sessionStorage.clear();
  });

  it("returns the fragment token, stores it in this tab, and clears it from the address bar", () => {
    const { replaceState, history } = fakeHistory();

    expect(takeInvitationToken(fakeLocation("#abc123"), history)).toBe("abc123");
    expect(replaceState).toHaveBeenCalledWith(null, "", "/app/join");
    expect(sessionStorage.getItem("inquiry.invitation-link")).toBe("abc123");
    expect(sessionStorage.getItem("inquiry.pending-invite")).toBeNull();
  });

  it("never treats the bound pending-action envelope as a URL token", () => {
    sessionStorage.setItem("inquiry.pending-invite", JSON.stringify({
      version: 1, token: "invite-token", email: "alex@example.com", createdAt: Date.now(), userId: "subject-a",
    }));
    const { history } = fakeHistory();

    expect(takeInvitationToken(fakeLocation(""), history)).toBe("");
  });

  it("leaves history alone when there is no token", () => {
    const { replaceState, history } = fakeHistory();

    expect(takeInvitationToken(fakeLocation(""), history)).toBe("");
    expect(replaceState).not.toHaveBeenCalled();
  });
});
