import { useState, type SubmitEvent } from "react";
import { Link, Navigate } from "react-router";
import { Button } from "@/shared/ui/button";
import { Input } from "@/shared/ui/input";
import { Label } from "@/shared/ui/label";
import { ErrorState } from "@/shared/ui/error-state";
import { LoadingState } from "@/shared/ui/loading-state";
import { errorMessage } from "./errorMessage";
import { AuthFrame } from "./AuthFrame";
import { useLogin, useLogout, useSession, useSignup } from "./useSession";
import { resendSignupConfirmation } from "./api";

export function AuthPage({ mode }: { mode: "login" | "signup" }) {
  const session = useSession();
  const login = useLogin();
  const logout = useLogout();
  const signup = useSignup();
  const [error, setError] = useState<string | undefined>();
  const [notice, setNotice] = useState<string | undefined>();
  const [confirmationEmail, setConfirmationEmail] = useState<string>();
  const [resendPending, setResendPending] = useState(false);
  const isSignup = mode === "signup";
  const pending = login.isPending || signup.isPending;

  async function resendConfirmation() {
    if (!confirmationEmail) return;
    setError(undefined);
    setResendPending(true);
    try {
      await resendSignupConfirmation(confirmationEmail, "/app/login");
      setNotice("If a confirmation is still required, check your inbox and spam folder for a message.");
    } catch (cause) {
      setError(errorMessage(cause));
    } finally {
      setResendPending(false);
    }
  }

  if (session.isPending) return <LoadingState />;
  if (session.isError) {
    return (
      <AuthFrame title="Sign-in status unavailable" lead="Retry account loading or sign out and sign in again.">
        <ErrorState error={session.error} onRetry={() => void session.refetch()} />
        {logout.isError ? <p className="rounded-md border border-destructive/30 bg-destructive/10 p-3 text-sm text-destructive" role="alert">{errorMessage(logout.error)}</p> : null}
        <Button variant="secondary" disabled={logout.isPending} onClick={() => { logout.mutate(); }}>Sign out</Button>
      </AuthFrame>
    );
  }
  if (session.data) return <Navigate to="/app" replace />;

  function handleSubmit(event: SubmitEvent<HTMLFormElement>) {
    event.preventDefault();
    setError(undefined);
    setNotice(undefined);
    setConfirmationEmail(undefined);
    const form = new FormData(event.currentTarget);
    const field = (name: string) => {
      const value = form.get(name);
      return typeof value === "string" ? value.trim() : "";
    };
    const password = form.get("password");
    const secret = typeof password === "string" ? password : "";
    const onError = (cause: unknown) => {
      setError(errorMessage(cause));
    };
    if (isSignup) {
      signup.mutate(
        { name: field("name"), email: field("email"), password: secret },
        { onError, onSuccess: (result) => {
          if (result.kind === "confirmation-requested") {
            const email = field("email");
            setConfirmationEmail(email);
            setNotice("If this address can create a new account, check your inbox and spam folder for a confirmation link. If you already have an account, sign in or reset your password.");
          }
        } },
      );
    } else {
      login.mutate({ email: field("email"), password: secret }, { onError });
    }
  }

  return (
    <AuthFrame
      title={isSignup ? "Create your account" : "Sign in to Inquiry"}
      lead={isSignup
        ? "Create your Inquiry account to get started."
        : "Use your Inquiry account. Mailbox passwords are only entered when you connect a channel."}
    >
      <form className="mt-6 grid gap-4" onSubmit={handleSubmit}>
        {isSignup ? <div className="grid gap-2"><Label htmlFor="auth-name">Your name</Label><Input id="auth-name" name="name" autoComplete="name" required disabled={Boolean(confirmationEmail)} /></div> : null}
        <div className="grid gap-2"><Label htmlFor="auth-email">Work email</Label><Input id="auth-email" name="email" type="email" autoComplete="email" required disabled={Boolean(confirmationEmail)} /></div>
        <div className="grid gap-2"><Label htmlFor="auth-password">Password</Label><Input id="auth-password" name="password" type="password" autoComplete={isSignup ? "new-password" : "current-password"} required disabled={Boolean(confirmationEmail)} /></div>
        {error ? (
          <p className="rounded-md border border-destructive/30 bg-destructive/10 p-3 text-sm text-destructive" role="alert">
            {error}
          </p>
        ) : null}
        {notice ? <p className={confirmationEmail ? "rounded-md border border-border bg-muted p-3 text-sm" : "text-sm text-muted-foreground"} role="status">{notice}</p> : null}
        {confirmationEmail ? (
          <Button type="button" variant="secondary" disabled={resendPending} onClick={() => { void resendConfirmation(); }}>Resend confirmation email</Button>
        ) : null}
        {confirmationEmail ? <Button type="button" variant="link" onClick={() => {
          setConfirmationEmail(undefined);
          setNotice(undefined);
          setError(undefined);
        }}>Use a different email</Button> : null}
        <Button type="submit" variant="default" className="mt-1 w-full" disabled={pending || Boolean(confirmationEmail)} aria-busy={pending}>
          {confirmationEmail ? "Signup request received" : isSignup ? "Create account" : "Sign in"}
        </Button>
      </form>
      <p className="mt-6 text-center text-sm text-muted-foreground">
        {isSignup ? "Already have an account? " : "New to Inquiry? "}
        <Link to={isSignup ? "/app/login" : "/app/signup"}>{isSignup ? "Sign in" : "Create an account"}</Link>
      </p>
      {!isSignup ? <p className="mt-3 text-center text-sm"><Link className="font-medium text-primary underline-offset-4 hover:underline" to="/app/forgot-password">Forgot password?</Link></p> : null}
    </AuthFrame>
  );
}
