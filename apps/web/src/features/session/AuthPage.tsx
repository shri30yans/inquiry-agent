import { useState, type SubmitEvent } from "react";
import { Link, Navigate } from "react-router";
import { Button } from "@/shared/ui/Button";
import { TextField } from "@/shared/ui/Field";
import { LoadingState, errorText } from "@/shared/ui/States";
import { BrandMark } from "@/shared/ui/BrandMark";
import { useLogin, useSession, useSignup } from "./useSession";
import styles from "./AuthPage.module.css";

const MIN_PASSWORD_LENGTH = 10;

export function AuthPage({ mode }: { mode: "login" | "signup" }) {
  const session = useSession();
  const login = useLogin();
  const signup = useSignup();
  const [error, setError] = useState<string | undefined>();
  const isSignup = mode === "signup";
  const pending = login.isPending || signup.isPending;

  if (session.isPending) return <LoadingState />;
  if (session.data) return <Navigate to="/app" replace />;

  function handleSubmit(event: SubmitEvent<HTMLFormElement>) {
    event.preventDefault();
    setError(undefined);
    const form = new FormData(event.currentTarget);
    const field = (name: string) => {
      const value = form.get(name);
      return typeof value === "string" ? value.trim() : "";
    };
    const onError = (cause: unknown) => {
      setError(errorText(cause));
    };
    if (isSignup) {
      signup.mutate(
        { name: field("name"), organization: field("organization"), email: field("email"), password: field("password") },
        { onError },
      );
    } else {
      login.mutate({ email: field("email"), password: field("password") }, { onError });
    }
  }

  return (
    <main className={styles.screen}>
      <div className={styles.card}>
        <a href="/" className={styles.brand}>
          <BrandMark />
        </a>
        <h1 className={styles.title}>{isSignup ? "Create your workspace" : "Sign in to Inquiry"}</h1>
        <p className={styles.lead}>
          {isSignup
            ? "Set up a shared workspace for your team. You'll connect email and WhatsApp next."
            : "Use your Inquiry account. Mailbox passwords are only entered when you connect a channel."}
        </p>
        <form className={styles.form} onSubmit={handleSubmit}>
          {isSignup ? (
            <>
              <TextField label="Your name" name="name" autoComplete="name" required />
              <TextField label="Business name" name="organization" autoComplete="organization" required />
            </>
          ) : null}
          <TextField label="Work email" name="email" type="email" autoComplete="email" required />
          <TextField
            label="Password"
            name="password"
            type="password"
            autoComplete={isSignup ? "new-password" : "current-password"}
            minLength={MIN_PASSWORD_LENGTH}
            hint={isSignup ? `At least ${MIN_PASSWORD_LENGTH} characters.` : undefined}
            required
          />
          {error ? (
            <p className={styles.error} role="alert">
              {error}
            </p>
          ) : null}
          <Button type="submit" variant="primary" pending={pending} className={styles.submit}>
            {isSignup ? "Create workspace" : "Sign in"}
          </Button>
        </form>
        <p className={styles.switch}>
          {isSignup ? "Already have an account? " : "New to Inquiry? "}
          <Link to={isSignup ? "/app/login" : "/app/signup"}>{isSignup ? "Sign in" : "Create a workspace"}</Link>
        </p>
      </div>
    </main>
  );
}
