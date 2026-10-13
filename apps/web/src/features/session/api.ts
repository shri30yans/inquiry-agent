import { ApiError, request } from "@/shared/api/client";

export type Role = "owner" | "admin" | "agent";

export interface Workspace {
  id: string;
  name: string;
  role: Role;
}

export interface Session {
  user: { id: string; name: string; email?: string };
  workspaces: Workspace[];
}

export interface SignupInput {
  name: string;
  organization: string;
  email: string;
  password: string;
}

export const sessionKey = ["session"] as const;

/** Returns the signed-in session, or null when there is none. */
export async function fetchSession(): Promise<Session | null> {
  try {
    return await request<Session>("/me");
  } catch (error) {
    if (error instanceof ApiError && error.isUnauthorized) return null;
    throw error;
  }
}

export function login(email: string, password: string): Promise<Session> {
  return request<Session>("/login", { method: "POST", body: { email, password } });
}

export function signup(input: SignupInput): Promise<Session> {
  return request<Session>("/signup", { method: "POST", body: input });
}

export async function logout(): Promise<void> {
  await request("/logout", { method: "POST" });
}

/** Admins and owners configure the workspace; agents work in it. */
export function canManage(role: Role): boolean {
  return role === "owner" || role === "admin";
}
