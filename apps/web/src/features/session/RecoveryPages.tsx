import { useEffect, useState, useSyncExternalStore, type SubmitEvent } from "react";
import { Link } from "react-router";
import { Button } from "@/shared/ui/Button";
import { TextField } from "@/shared/ui/Field";
import { AuthFrame } from "./AuthFrame";
import { ErrorState, LoadingState, errorText } from "@/shared/ui/States";
import { hasPasswordRecoverySession, hasSupabaseConfig, subscribeAuthState, supabase } from "@/shared/api/supabase";
import { requestPasswordReset, updatePassword } from "./api";
import styles from "./AuthPage.module.css";

export function ForgotPasswordPage() {
  const [error, setError] = useState<string>();
  const [sent, setSent] = useState(false);
  const [pending, setPending] = useState(false);

  async function handleSubmit(event: SubmitEvent<HTMLFormElement>) {
    event.preventDefault();
    setError(undefined);
    setSent(false);
    setPending(true);
    const form = new FormData(event.currentTarget);
    const email = form.get("email");
    try {
      await requestPasswordReset(typeof email === "string" ? email : "");
      setSent(true);
    } catch (cause) {
      setError(errorText(cause));
    } finally {
      setPending(false);
    }
  }

  if (!hasSupabaseConfig()) {
    return <ErrorState error={new Error("Supabase Auth is not configured. Set VITE_SUPABASE_URL and VITE_SUPABASE_ANON_KEY.")} />;
  }

  return (
    <AuthFrame title="Reset your password" lead="Enter the email address on your Inquiry account. If it exists, we’ll send a secure reset link.">
      <form className={styles.form} onSubmit={(event) => { void handleSubmit(event); }}>
        <TextField label="Work email" name="email" type="email" autoComplete="email" required />
        {error ? <p className={styles.error} role="alert">{error}</p> : null}
        {sent ? <p className={styles.notice} role="status">If an account exists for that address, a reset link is on its way. Check your inbox and spam folder.</p> : null}
        <Button type="submit" variant="primary" pending={pending} className={styles.submit}>Send reset link</Button>
      </form>
      <p className={styles.switch}><Link to="/app/login">Back to sign in</Link></p>
    </AuthFrame>
  );
}

export function ResetPasswordPage() {
  const recoverySession = useSyncExternalStore(subscribeAuthState, hasPasswordRecoverySession, () => false);
  const [checking, setChecking] = useState(true);
  const [sessionPresent, setSessionPresent] = useState(false);
  const [error, setError] = useState<string>();
  const [updated, setUpdated] = useState(false);
  const [pending, setPending] = useState(false);

  useEffect(() => {
    let active = true;
    void supabase.auth.getSession().then(({ data, error: sessionError }) => {
      if (!active) return;
      setSessionPresent(!sessionError && Boolean(data.session));
      setChecking(false);
    }).catch(() => {
      if (active) {
        setSessionPresent(false);
        setChecking(false);
      }
    });
    return () => {
      active = false;
    };
  }, []);

  async function handleSubmit(event: SubmitEvent<HTMLFormElement>) {
    event.preventDefault();
    setError(undefined);
    const form = new FormData(event.currentTarget);
    const password = form.get("password");
    const confirmation = form.get("confirm-password");
    if (typeof password !== "string" || password === "") {
      setError("Enter a new password.");
      return;
    }
    if (password !== confirmation) {
      setError("The passwords do not match.");
      return;
    }
    setPending(true);
    try {
      await updatePassword(password);
      setUpdated(true);
    } catch (cause) {
      setError(errorText(cause));
    } finally {
      setPending(false);
    }
  }

  if (!hasSupabaseConfig()) {
    return <ErrorState error={new Error("Supabase Auth is not configured. Set VITE_SUPABASE_URL and VITE_SUPABASE_ANON_KEY.")} />;
  }
  if (checking) return <LoadingState label="Checking your reset link" />;
  if (updated) {
    return (
      <AuthFrame title="Password updated" lead="Your password has been changed. Sign in with your new password.">
        <p className={styles.switch}><Link to="/app/login">Continue to sign in</Link></p>
      </AuthFrame>
    );
  }
  if (!sessionPresent || !recoverySession) {
    return (
      <AuthFrame title="This reset link has expired" lead="Request a new password reset email to continue.">
        <p className={styles.switch}><Link to="/app/forgot-password">Request another link</Link></p>
      </AuthFrame>
    );
  }

  return (
    <AuthFrame title="Choose a new password" lead="Enter and confirm your new password.">
      <form className={styles.form} onSubmit={(event) => { void handleSubmit(event); }}>
        <TextField label="New password" name="password" type="password" autoComplete="new-password" required />
        <TextField label="Confirm password" name="confirm-password" type="password" autoComplete="new-password" required />
        {error ? <p className={styles.error} role="alert">{error}</p> : null}
        <Button type="submit" variant="primary" pending={pending} className={styles.submit}>Update password</Button>
      </form>
    </AuthFrame>
  );
}
