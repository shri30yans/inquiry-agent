import { describe, expect, it, vi } from "vitest";
import { takeInvitationToken } from "./invitations";

function fakeLocation(hash: string): Location {
  return { hash, pathname: "/app/join", search: "" } as Location;
}

function fakeHistory() {
  const replaceState = vi.fn();
  return { replaceState, history: { state: null, replaceState } as unknown as History };
}

describe("takeInvitationToken", () => {
  it("returns the fragment token and clears it from the address bar", () => {
    const { replaceState, history } = fakeHistory();

    expect(takeInvitationToken(fakeLocation("#abc123"), history)).toBe("abc123");
    expect(replaceState).toHaveBeenCalledWith(null, "", "/app/join");
  });

  it("leaves history alone when there is no token", () => {
    const { replaceState, history } = fakeHistory();

    expect(takeInvitationToken(fakeLocation(""), history)).toBe("");
    expect(replaceState).not.toHaveBeenCalled();
  });
});
