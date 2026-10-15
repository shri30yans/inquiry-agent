import { QueryClient } from "@tanstack/react-query";
import { describe, expect, it } from "vitest";
import { sessionKey } from "@/features/session/api";
import { ApiError } from "@/shared/api/client";
import { createQueryClient } from "./queryClient";
import { createAuthCacheHandler } from "./sessionCache";

describe("user-scoped query cache", () => {
  it("clears user data and session on sign-out", () => {
    const client = new QueryClient();
    const onAuthState = createAuthCacheHandler(client);
    onAuthState("INITIAL_SESSION", "user-a");
    client.setQueryData(["conversations", "shared-workspace"], [{ id: "private" }]);

    onAuthState("SIGNED_OUT", null);

    expect(client.getQueryData(["conversations", "shared-workspace"])).toBeUndefined();
    expect(client.getQueryData(sessionKey)).toBeNull();
  });

  it("clears prior identity data when Supabase switches users", () => {
    const client = new QueryClient();
    const onAuthState = createAuthCacheHandler(client);
    onAuthState("INITIAL_SESSION", "user-a");
    client.setQueryData(["conversations", "shared-workspace"], [{ id: "private" }]);
    client.setQueryData(sessionKey, { user: { id: "user-a" } });

    onAuthState("SIGNED_IN", "user-b");

    expect(client.getQueryData(["conversations", "shared-workspace"])).toBeUndefined();
    expect(client.getQueryData(sessionKey)).toBeNull();
  });

  it("clears all cached user data when an API query returns 401", async () => {
    const client = createQueryClient();
    client.setQueryData(["conversations", "shared-workspace"], [{ id: "private" }]);
    client.setQueryData(sessionKey, { user: { id: "user-a" } });

    await expect(client.query({
      queryKey: ["unauthorized"],
      queryFn: () => Promise.reject(new ApiError(401, "expired")),
      retry: false,
    })).rejects.toBeInstanceOf(ApiError);

    expect(client.getQueryData(["conversations", "shared-workspace"])).toBeUndefined();
    expect(client.getQueryData(sessionKey)).toBeNull();
  });
});
