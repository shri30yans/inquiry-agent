import { request, type RequestOptions } from "@/shared/api/client";
import { currentProviderIdentity } from "./provider";

/** Sends an account action with a bearer token captured for the intended provider user. */
export async function requestForCurrentIdentity<T>(path: string, options: Omit<RequestOptions, "expectedUserId">): Promise<T> {
  const identity = await currentProviderIdentity();
  if (!identity) throw new Error("Sign in to continue.");
  const result = await request<T>(path, { ...options, expectedUserId: identity.id });
  const latest = await currentProviderIdentity();
  if (latest?.id !== identity.id) throw new Error("Your sign-in changed. Please try again.");
  return result;
}
