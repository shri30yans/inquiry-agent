import { useState, type SubmitEvent } from "react";
import { Link, Navigate } from "react-router";
import { Button } from "@/shared/ui/Button";
import { TextField } from "@/shared/ui/Field";
import { ErrorState, LoadingState, errorText } from "@/shared/ui/States";
import { AuthFrame } from "./AuthFrame";
import { useLogin, useLogout, useSession, useSignup } from "./useSession";
import { resendSignupConfirmation } from "./api";
import styles from "./AuthPage.module.css";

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
      setError(errorText(cause));
    } finally {
      setResendPending(false);
    }
  }

  if (session.isPending) return <LoadingState />;
  if (session.isError) {
    return (
      <AuthFrame title="Sign-in status unavailable" lead="Retry account loading or sign out and sign in again.">
        <ErrorState error={session.error} onRetry={() => void session.refetch()} />
        {logout.isError ? <p className={styles.error} role="alert">{errorText(logout.error)}</p> : null}
        <Button variant="secondary" pending={logout.isPending} onClick={() => { logout.mutate(); }}>Sign out</Button>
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
      setError(errorText(cause));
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
      <form className={styles.form} onSubmit={handleSubmit}>
        {isSignup ? <TextField label="Your name" name="name" autoComplete="name" required disabled={Boolean(confirmationEmail)} /> : null}
        <TextField label="Work email" name="email" type="email" autoComplete="email" required disabled={Boolean(confirmationEmail)} />
        <TextField
          label="Password"
          name="password"
          type="password"
          autoComplete={isSignup ? "new-password" : "current-password"}
          required
          disabled={Boolean(confirmationEmail)}
        />
        {error ? (
          <p className={styles.error} role="alert">
            {error}
          </p>
        ) : null}
        {notice ? <p className={confirmationEmail ? styles.notice : styles.lead} role="status">{notice}</p> : null}
        {confirmationEmail ? (
          <Button type="button" variant="secondary" pending={resendPending} onClick={() => { void resendConfirmation(); }}>Resend confirmation email</Button>
        ) : null}
        {confirmationEmail ? <Button type="button" variant="link" onClick={() => {
          setConfirmationEmail(undefined);
          setNotice(undefined);
          setError(undefined);
        }}>Use a different email</Button> : null}
        <Button type="submit" variant="primary" pending={pending} className={styles.submit} disabled={Boolean(confirmationEmail)}>
          {confirmationEmail ? "Signup request received" : isSignup ? "Create account" : "Sign in"}
        </Button>
      </form>
      <p className={styles.switch}>
        {isSignup ? "Already have an account? " : "New to Inquiry? "}
        <Link to={isSignup ? "/app/login" : "/app/signup"}>{isSignup ? "Sign in" : "Create an account"}</Link>
      </p>
      {!isSignup ? <p className={styles.auxiliary}><Link to="/app/forgot-password">Forgot password?</Link></p> : null}
    </AuthFrame>
  );
}
