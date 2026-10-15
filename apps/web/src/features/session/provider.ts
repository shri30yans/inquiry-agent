import { hasSupabaseConfig, supabase } from "@/shared/api/supabase";

export interface ProviderIdentity {
  id: string;
  email?: string;
}

export function requireProvider(): void {
  if (!hasSupabaseConfig()) throw new Error("Add VITE_SUPABASE_URL and VITE_SUPABASE_ANON_KEY to apps/web/.env.local.");
}

export async function currentProviderIdentity(): Promise<ProviderIdentity | null> {
  const { data, error } = await supabase.auth.getSession();
  if (error) throw error;
  return data.session ? { id: data.session.user.id, email: data.session.user.email } : null;
}

export async function signInWithPassword(email: string, password: string): Promise<void> {
  requireProvider();
  const { error } = await supabase.auth.signInWithPassword({ email, password });
  if (error) throw error;
}

export async function signUpWithEmail(input: { name: string; email: string; password: string; redirectTo: string }): Promise<boolean> {
  requireProvider();
  const signIn = await supabase.auth.signInWithPassword({ email: input.email.trim(), password: input.password });
  if (!signIn.error) return Boolean(signIn.data.session);
  if (signIn.error.code === "email_not_confirmed") return false;
  if (signIn.error.code !== "invalid_credentials") throw signIn.error;

  const { data, error } = await supabase.auth.signUp({
    email: input.email.trim(),
    password: input.password,
    options: { data: { name: input.name.trim() }, emailRedirectTo: input.redirectTo },
  });
  if (error) throw error;
  return Boolean(data.session);
}

export async function requestPasswordReset(email: string, redirectTo: string): Promise<void> {
  requireProvider();
  const { error } = await supabase.auth.resetPasswordForEmail(email.trim(), { redirectTo });
  if (error) throw error;
}

export async function resendSignupConfirmation(email: string, redirectTo: string): Promise<void> {
  requireProvider();
  const { error } = await supabase.auth.resend({ type: "signup", email: email.trim(), options: { emailRedirectTo: redirectTo } });
  if (error) throw error;
}

export async function updateProviderPassword(password: string): Promise<void> {
  requireProvider();
  const identity = await currentProviderIdentity();
  if (!identity) throw new Error("This password reset link is invalid or has expired. Request a new one.");
  const { error } = await supabase.auth.updateUser({ password });
  if (error) throw error;
  await signOutLocal();
}

export async function signOutLocal(): Promise<void> {
  requireProvider();
  const { error } = await supabase.auth.signOut({ scope: "local" });
  if (error) throw error;
}
