import { useState, type SubmitEvent } from "react";
import { useNavigate } from "react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Button } from "@/shared/ui/button";
import { Input } from "@/shared/ui/input";
import { Label } from "@/shared/ui/label";
import { AuthFrame } from "./AuthFrame";
import { ErrorState } from "@/shared/ui/error-state";
import { LoadingState } from "@/shared/ui/loading-state";
import { errorMessage } from "./errorMessage";
import { dateTime } from "@/shared/lib/format";
import { loginAndJoin, resendSignupConfirmation, sessionKey, signupWithInvitation, type Session } from "./api";
import { acceptInvitation, previewInvitation, takeInvitationToken } from "./invitations";
import { useLogout, useSelectAccount, useSession } from "./useSession";

const formClass = "mt-6 grid gap-4";
const errorClass = "rounded-md border border-destructive/30 bg-destructive/10 p-3 text-sm text-destructive";
const submitClass = "mt-1 w-full";
const switchClass = "mt-6 text-center text-sm text-muted-foreground";

type Mode = "signup" | "login";

/** Accepts an invite link: preview the account, then join as a new or existing user. */
export function JoinPage() {
  const [token] = useState(() => takeInvitationToken(window.location, window.history));
  const session = useSession();
  const logout = useLogout();
  const preview = useQuery({
    queryKey: ["invitation-preview", token],
    queryFn: () => previewInvitation(token),
    enabled: token !== "",
    retry: false,
    staleTime: Infinity,
  });

  if (!token) {
    return <AuthFrame title="This invite link is incomplete" lead="Ask the person who invited you to send the full link again." />;
  }
  if (preview.isPending || session.isPending) return <LoadingState label="Checking your invitation" />;
  if (preview.isError) {
    return <AuthFrame title="This invite link can't be used" lead={errorMessage(preview.error)} />;
  }
  if (session.isError) {
    return (
      <AuthFrame title="Sign-in status is unavailable" lead="Retry account loading or sign out and sign in again.">
        <ErrorState error={session.error} onRetry={() => void session.refetch()} />
        {logout.isError ? <p className={errorClass} role="alert">{errorMessage(logout.error)}</p> : null}
        <Button variant="secondary" disabled={logout.isPending} onClick={() => { logout.mutate(); }}>Sign out</Button>
      </AuthFrame>
    );
  }

  const { workspace_id: accountId, workspace_name: accountName, role, expires_at: expiresAt } = preview.data;
  return (
    <AuthFrame title={`Join ${accountName}`} lead={`You've been invited as ${role === "agent" ? "a teammate" : `an ${role}`}. This link works once and expires ${dateTime(expiresAt)}.`}>
      {session.data
        ? <AcceptAsCurrentUser token={token} session={session.data} accountId={accountId} />
        : <JoinForm token={token} />}
    </AuthFrame>
  );
}

function useJoinComplete() {
  const client = useQueryClient();
  const navigate = useNavigate();
  return (session: Session) => {
    client.setQueryData(sessionKey, session);
    void navigate("/app", { replace: true });
  };
}

function AcceptAsCurrentUser({ token, session, accountId }: { token: string; session: Session; accountId: string }) {
  const complete = useJoinComplete();
  const navigate = useNavigate();
  const selectAccount = useSelectAccount();
  const existing = session.workspaces.find((workspace) => workspace.id === accountId);
  const accept = useMutation({ mutationFn: () => acceptInvitation(token), onSuccess: (next) => { complete(next); } });
  if (existing) {
    return (
      <div className={formClass}>
        <p>You already have access to this account.</p>
        {selectAccount.isError ? <p className={errorClass} role="alert">{errorMessage(selectAccount.error)}</p> : null}
        <Button variant="default" className={submitClass} disabled={selectAccount.isPending} onClick={() => {
          selectAccount.mutate(
            { accountId },
            { onSuccess: () => { void navigate("/app", { replace: true }); } },
          );
        }}>
          Open account
        </Button>
      </div>
    );
  }
  return (
    <div className={formClass}>
      <p>
        Signed in as <strong>{session.user.email ?? session.user.name}</strong>.
      </p>
      {accept.isError ? (
        <p className={errorClass} role="alert">
          {errorMessage(accept.error)}
        </p>
      ) : null}
      <Button variant="default" className={submitClass} disabled={accept.isPending} onClick={() => { accept.mutate(); }}>
        Join account
      </Button>
    </div>
  );
}

function JoinForm({ token }: { token: string }) {
  const [mode, setMode] = useState<Mode>("signup");
  const [notice, setNotice] = useState<string | undefined>();
  const [resendError, setResendError] = useState<string>();
  const [confirmationEmail, setConfirmationEmail] = useState<string>();
  const [resendPending, setResendPending] = useState(false);
  const complete = useJoinComplete();
  const join = useMutation({
    mutationFn: async (fields: { name: string; email: string; password: string }) => {
      if (mode === "signup") return signupWithInvitation({ token, ...fields });
      return loginAndJoin(token, fields.email, fields.password);
    },
    onSuccess: (session, variables) => {
      if (session) complete(session);
      else {
        setConfirmationEmail(variables.email);
        setNotice("If this address can create an account, check your inbox for a confirmation link, then return here. If you already have an account, sign in instead.");
      }
    },
  });

  function handleSubmit(event: SubmitEvent<HTMLFormElement>) {
    event.preventDefault();
    setNotice(undefined);
    setResendError(undefined);
    const form = new FormData(event.currentTarget);
    const field = (name: string) => {
      const value = form.get(name);
      return typeof value === "string" ? value.trim() : "";
    };
    const password = form.get("password");
    join.mutate({ name: field("name"), email: field("email"), password: typeof password === "string" ? password : "" });
  }

  async function resendConfirmation() {
    if (!confirmationEmail) return;
    setNotice(undefined);
    setResendError(undefined);
    setResendPending(true);
    try {
      await resendSignupConfirmation(confirmationEmail, "/app/join", token);
      setNotice(`If ${confirmationEmail} still needs confirmation, confirmation has been requested. Check your inbox and spam folder.`);
    } catch (cause) {
      setResendError(errorMessage(cause));
    } finally {
      setResendPending(false);
    }
  }

  return (
    <>
      <form className={formClass} onSubmit={handleSubmit}>
        {mode === "signup" ? <div className="grid gap-2"><Label htmlFor="join-name">Your name</Label><Input id="join-name" name="name" autoComplete="name" required disabled={Boolean(confirmationEmail)} /></div> : null}
        <div className="grid gap-2"><Label htmlFor="join-email">Work email</Label><Input id="join-email" name="email" type="email" autoComplete="email" required disabled={Boolean(confirmationEmail)} /></div>
        <div className="grid gap-2"><Label htmlFor="join-password">Password</Label><Input id="join-password" name="password" type="password" autoComplete={mode === "signup" ? "new-password" : "current-password"} required disabled={Boolean(confirmationEmail)} /></div>
        {join.isError ? (
          <p className={errorClass} role="alert">
            {errorMessage(join.error)}
          </p>
        ) : null}
        {notice ? <p className="text-sm text-muted-foreground" role="status">{notice}</p> : null}
        {resendError ? <p className={errorClass} role="alert">{resendError}</p> : null}
        {confirmationEmail ? <Button type="button" variant="secondary" disabled={resendPending} onClick={() => { void resendConfirmation(); }}>Resend confirmation email</Button> : null}
        <Button type="submit" variant="default" className={submitClass} disabled={join.isPending || Boolean(confirmationEmail)} aria-busy={join.isPending}>
          {confirmationEmail ? "Signup request received" : mode === "signup" ? "Create account and join" : "Sign in and join"}
        </Button>
      </form>
      <p className={switchClass}>
        {mode === "signup" ? "Already have an Inquiry account? " : "New to Inquiry? "}
        <button type="button" className="font-medium text-primary underline-offset-4 hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring" onClick={() => { setMode(mode === "signup" ? "login" : "signup"); join.reset(); setNotice(undefined); setConfirmationEmail(undefined); setResendError(undefined); }}>
          {mode === "signup" ? "Sign in instead" : "Create an account"}
        </button>
      </p>
    </>
  );
}
