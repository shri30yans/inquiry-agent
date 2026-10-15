import { createClient } from "@supabase/supabase-js";

const url = import.meta.env.VITE_SUPABASE_URL;
const anonKey = import.meta.env.VITE_SUPABASE_ANON_KEY;

export const supabase = createClient(url || "http://127.0.0.1:54321", anonKey || "missing-anon-key", {
  auth: { autoRefreshToken: true, persistSession: true, detectSessionInUrl: true },
});

let passwordRecoverySession = false;
const authStateListeners = new Set<() => void>();

/** The app-level Supabase listener reports auth events here for shared UI state. */
export function recordAuthState(event: string): void {
  if (event === "PASSWORD_RECOVERY") passwordRecoverySession = true;
  if (event === "SIGNED_OUT") passwordRecoverySession = false;
  for (const listener of authStateListeners) listener();
}

export function subscribeAuthState(listener: () => void): () => void {
  authStateListeners.add(listener);
  return () => authStateListeners.delete(listener);
}

export function hasPasswordRecoverySession(): boolean {
  return passwordRecoverySession;
}

export function hasSupabaseConfig(): boolean {
  return Boolean(url && anonKey);
}
