import { beforeEach, describe, expect, it, vi } from "vitest";

const mocks = vi.hoisted(() => {
  class TestApiError extends Error {
    status: number;
    constructor(status: number, message: string) { super(message); this.status = status; }
    get isUnauthorized() { return this.status === 401; }
  }
  return {
    request: vi.fn(),
    getSession: vi.fn(),
    signOut: vi.fn(),
    signInWithPassword: vi.fn(),
    signUp: vi.fn(),
    ApiError: TestApiError,
  };
});

vi.mock("@/shared/api/client", () => ({ ApiError: mocks.ApiError, request: mocks.request }));
vi.mock("@/shared/api/supabase", () => ({
  hasSupabaseConfig: () => true,
  supabase: { auth: { getSession: mocks.getSession, signOut: mocks.signOut, signInWithPassword: mocks.signInWithPassword, signUp: mocks.signUp } },
}));

import { fetchSession, invalidateSessionHydrations, pendingInviteKey, selectAccount, signup } from "./api";

const accountSession = {
  user: { id: "app-user-a", name: "Alex", email: "alex@example.com" },
  account: { id: "account-a", name: "Alex's account", role: "owner" as const },
  workspaces: [],
};

function providerSession(userId = "subject-a", email = "alex@example.com") {
  return { data: { session: { user: { id: userId, email } } }, error: null };
}

beforeEach(() => {
  invalidateSessionHydrations();
  localStorage.clear();
  sessionStorage.clear();
  window.history.replaceState({}, "", "/app/login");
  mocks.getSession.mockResolvedValue(providerSession());
  mocks.signOut.mockResolvedValue({ error: null });
  mocks.signInWithPassword.mockResolvedValue({
    data: { session: null },
    error: Object.assign(new Error("Invalid login credentials"), { code: "invalid_credentials" }),
  });
  mocks.signUp.mockResolvedValue({ data: { session: null }, error: null });
  mocks.request.mockResolvedValue(accountSession);
  vi.clearAllMocks();
});

describe("canonical account session hydration", () => {
  it("keeps signup provider-only until the identity has a session", async () => {
    await expect(signup({ name: "Alex", email: "alex@example.com", password: "short7" }))
      .resolves.toEqual({ kind: "confirmation-requested" });

    expect(mocks.signUp).toHaveBeenCalledWith({
      email: "alex@example.com",
      password: "short7",
      options: { data: { name: "Alex" }, emailRedirectTo: `${window.location.origin}/app/login` },
    });
    expect(mocks.request).not.toHaveBeenCalled();
    expect(localStorage.getItem("inquiry.pending-workspace")).toBeNull();
  });

  it("signs an existing confirmed account in and hydrates its account instead of resending confirmation", async () => {
    mocks.signInWithPassword.mockResolvedValue({ data: { session: { user: { id: "subject-a" } } }, error: null });

    await expect(signup({ name: "Alex", email: "alex@example.com", password: "right-password" }))
      .resolves.toEqual({ kind: "signed-in", session: accountSession });

    expect(mocks.signUp).not.toHaveBeenCalled();
    expect(mocks.request).toHaveBeenCalledWith("/account/session", { method: "POST", body: {}, expectedUserId: "subject-a" });
  });

  it("binds account selection to the provider subject instead of the app user UUID", async () => {
    await expect(selectAccount("account-a")).resolves.toEqual(accountSession);

    expect(accountSession.user.id).toBe("app-user-a");
    expect(mocks.request).toHaveBeenCalledWith("/account/select", {
      method: "POST",
      body: { account_id: "account-a" },
      expectedUserId: "subject-a",
    });
  });

  it("does not fall back to signup after a provider or network failure", async () => {
    mocks.signInWithPassword.mockRejectedValue(new Error("Network unavailable."));

    await expect(signup({ name: "Alex", email: "alex@example.com", password: "short7" })).rejects.toThrow("Network unavailable.");
    expect(mocks.signUp).not.toHaveBeenCalled();
  });

  it("shares one in-flight account ensure for concurrent reads of the same identity", async () => {
    let resolveRequest: ((value: typeof accountSession) => void) | undefined;
    mocks.request.mockImplementation(() => new Promise((resolve) => { resolveRequest = resolve; }));

    const first = fetchSession();
    const second = fetchSession();
    await vi.waitFor(() => { expect(mocks.request).toHaveBeenCalledTimes(1); });
    if (resolveRequest) resolveRequest(accountSession);

    await expect(Promise.all([first, second])).resolves.toEqual([accountSession, accountSession]);
    expect(mocks.request).toHaveBeenCalledWith("/account/session", { method: "POST", body: {}, expectedUserId: "subject-a" });
  });

  it("fences a concurrent identity switch for every waiter on the old hydration", async () => {
    let rejectFirst: ((reason: unknown) => void) | undefined;
    let identity = providerSession("subject-a", "alex@example.com");
    const nextSession = {
      ...accountSession,
      user: { id: "app-user-b", name: "Sam", email: "sam@example.com" },
      account: { id: "account-b", name: "Sam's account", role: "owner" as const },
    };
    mocks.getSession.mockImplementation(() => Promise.resolve(identity));
    mocks.request.mockImplementation((_path: string, options: { expectedUserId: string }) => {
      if (options.expectedUserId === "subject-a") return new Promise((_resolve, reject) => { rejectFirst = reject; });
      return Promise.resolve(nextSession);
    });

    const first = fetchSession();
    const second = fetchSession();
    await vi.waitFor(() => { expect(mocks.request).toHaveBeenCalledTimes(1); });
    identity = providerSession("subject-b", "sam@example.com");
    invalidateSessionHydrations();
    if (rejectFirst) rejectFirst(new mocks.ApiError(500, "Old account request failed."));

    await expect(Promise.all([first, second])).resolves.toEqual([nextSession, nextSession]);
    expect(mocks.request).toHaveBeenCalledTimes(2);
    expect(mocks.request).toHaveBeenLastCalledWith("/account/session", { method: "POST", body: {}, expectedUserId: "subject-b" });
  });

  it("removes legacy workspace signup state without replaying its command", async () => {
    localStorage.setItem("inquiry.pending-workspace", JSON.stringify({ name: "Alex", organization: "Acme" }));
    window.history.replaceState({}, "", "/app/login?signup_name=Alex&signup_organization=Acme");

    await expect(fetchSession()).resolves.toEqual(accountSession);

    expect(localStorage.getItem("inquiry.pending-workspace")).toBeNull();
    expect(window.location.search).toBe("");
    expect(mocks.request).toHaveBeenCalledTimes(1);
    expect(mocks.request).toHaveBeenCalledWith("/account/session", { method: "POST", body: {}, expectedUserId: "subject-a" });
  });

  it("does not replay an invite that belongs to a different email identity", async () => {
    sessionStorage.setItem(pendingInviteKey, JSON.stringify({
      version: 1, token: "invite-token", email: "other@example.com", createdAt: Date.now(),
    }));

    await expect(fetchSession()).resolves.toEqual(accountSession);

    expect(mocks.request).toHaveBeenCalledTimes(1);
    expect(mocks.request).not.toHaveBeenCalledWith("/invitations/accept", expect.anything());
    expect(sessionStorage.getItem(pendingInviteKey)).toBeNull();
  });

  it("clears an accepted invite before account bootstrap retries", async () => {
    sessionStorage.setItem(pendingInviteKey, JSON.stringify({
      version: 1, token: "invite-token", email: "alex@example.com", createdAt: Date.now(),
    }));
    let accountAttempts = 0;
    mocks.request.mockImplementation((path: string) => {
      if (path === "/invitations/accept") return Promise.resolve(undefined);
      accountAttempts += 1;
      return accountAttempts === 1
        ? Promise.reject(new mocks.ApiError(500, "Account session unavailable."))
        : Promise.resolve(accountSession);
    });

    await expect(fetchSession()).rejects.toThrow("Account session unavailable.");
    expect(sessionStorage.getItem(pendingInviteKey)).toBeNull();
    await expect(fetchSession()).resolves.toEqual(accountSession);
    expect(mocks.request.mock.calls.filter(([path]) => path === "/invitations/accept")).toHaveLength(1);
  });

  it("keeps the provider identity signed in when account hydration fails", async () => {
    mocks.request.mockRejectedValue(new mocks.ApiError(403, "Account is unavailable."));

    await expect(fetchSession()).rejects.toThrow("Account is unavailable.");
    expect(mocks.signOut).not.toHaveBeenCalled();
  });
});
