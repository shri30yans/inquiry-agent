import { useState, type ReactNode, type SubmitEvent } from "react";
import { useNavigate } from "react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Button } from "@/shared/ui/Button";
import { TextField } from "@/shared/ui/Field";
import { BrandMark } from "@/shared/ui/BrandMark";
import { LoadingState, errorText } from "@/shared/ui/States";
import { dateTime } from "@/shared/lib/format";
import { login, sessionKey, type Session } from "./api";
import { acceptInvitation, previewInvitation, signupWithInvitation, takeInvitationToken } from "./invitations";
import { useSession } from "./useSession";
import { workspacePath } from "./workspace";
import styles from "./AuthPage.module.css";

type Mode = "signup" | "login";

/** Accepts an invite link: preview the workspace, then join as a new or existing user. */
export function JoinPage() {
  const [token] = useState(() => takeInvitationToken(window.location, window.history));
  const session = useSession();
  const preview = useQuery({
    queryKey: ["invitation-preview", token],
    queryFn: () => previewInvitation(token),
    enabled: token !== "",
    retry: false,
    staleTime: Infinity,
  });

  if (!token) {
    return <JoinFrame title="This invite link is incomplete" lead="Ask the person who invited you to send the full link again." />;
  }
  if (preview.isPending || session.isPending) return <LoadingState label="Checking your invitation" />;
  if (preview.isError) {
    return <JoinFrame title="This invite link can't be used" lead={errorText(preview.error)} />;
  }

  const { workspace_name: workspaceName, role, expires_at: expiresAt } = preview.data;
  return (
    <JoinFrame title={`Join ${workspaceName}`} lead={`You've been invited as ${role === "agent" ? "an agent" : `an ${role}`}. This link works once and expires ${dateTime(expiresAt)}.`}>
      {session.data ? <AcceptAsCurrentUser token={token} session={session.data} /> : <JoinForm token={token} />}
    </JoinFrame>
  );
}

function JoinFrame({ title, lead, children }: { title: string; lead: string; children?: ReactNode }) {
  return (
    <main className={styles.screen}>
      <div className={styles.card}>
        <a href="/" className={styles.brand}>
          <BrandMark />
        </a>
        <h1 className={styles.title}>{title}</h1>
        <p className={styles.lead}>{lead}</p>
        {children}
      </div>
    </main>
  );
}

function useJoinComplete() {
  const client = useQueryClient();
  const navigate = useNavigate();
  return (session: Session, workspaceName: string | undefined) => {
    client.setQueryData(sessionKey, session);
    const joined = session.workspaces.find((workspace) => workspace.name === workspaceName) ?? session.workspaces[0];
    void navigate(joined ? workspacePath(joined.id) : "/app", { replace: true });
  };
}

function AcceptAsCurrentUser({ token, session }: { token: string; session: Session }) {
  const complete = useJoinComplete();
  const preview = useQueryClient().getQueryData<{ workspace_name: string }>(["invitation-preview", token]);
  const accept = useMutation({ mutationFn: () => acceptInvitation(token), onSuccess: (next) => { complete(next, preview?.workspace_name); } });
  return (
    <div className={styles.form}>
      <p>
        Signed in as <strong>{session.user.email ?? session.user.name}</strong>.
      </p>
      {accept.isError ? (
        <p className={styles.error} role="alert">
          {errorText(accept.error)}
        </p>
      ) : null}
      <Button variant="primary" className={styles.submit} pending={accept.isPending} onClick={() => { accept.mutate(); }}>
        Join workspace
      </Button>
    </div>
  );
}

function JoinForm({ token }: { token: string }) {
  const [mode, setMode] = useState<Mode>("signup");
  const complete = useJoinComplete();
  const preview = useQueryClient().getQueryData<{ workspace_name: string }>(["invitation-preview", token]);
  const join = useMutation({
    mutationFn: async (fields: { name: string; email: string; password: string }) => {
      if (mode === "signup") return signupWithInvitation({ token, ...fields });
      await login(fields.email, fields.password);
      return acceptInvitation(token);
    },
    onSuccess: (session) => { complete(session, preview?.workspace_name); },
  });

  function handleSubmit(event: SubmitEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = new FormData(event.currentTarget);
    const field = (name: string) => {
      const value = form.get(name);
      return typeof value === "string" ? value.trim() : "";
    };
    join.mutate({ name: field("name"), email: field("email"), password: field("password") });
  }

  return (
    <>
      <form className={styles.form} onSubmit={handleSubmit}>
        {mode === "signup" ? <TextField label="Your name" name="name" autoComplete="name" required /> : null}
        <TextField label="Work email" name="email" type="email" autoComplete="email" required />
        <TextField
          label="Password"
          name="password"
          type="password"
          minLength={10}
          autoComplete={mode === "signup" ? "new-password" : "current-password"}
          hint={mode === "signup" ? "At least 10 characters." : undefined}
          required
        />
        {join.isError ? (
          <p className={styles.error} role="alert">
            {errorText(join.error)}
          </p>
        ) : null}
        <Button type="submit" variant="primary" className={styles.submit} pending={join.isPending}>
          {mode === "signup" ? "Create account and join" : "Sign in and join"}
        </Button>
      </form>
      <p className={styles.switch}>
        {mode === "signup" ? "Already have an Inquiry account? " : "New to Inquiry? "}
        <button type="button" className={styles.linkButton} onClick={() => { setMode(mode === "signup" ? "login" : "signup"); join.reset(); }}>
          {mode === "signup" ? "Sign in instead" : "Create an account"}
        </button>
      </p>
    </>
  );
}
