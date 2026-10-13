import { Navigate, Outlet, useParams } from "react-router";
import { useSession } from "@/features/session/useSession";
import { WorkspaceContext } from "@/features/session/workspace";
import { ErrorState, LoadingState } from "@/shared/ui/States";
import { Sidebar } from "./Sidebar";
import styles from "./WorkspaceLayout.module.css";

/**
 * Frame for every signed-in screen. The workspace comes from the URL and must
 * be one the session belongs to; anything else returns to the default
 * workspace rather than showing another tenant's empty shell.
 */
export function WorkspaceLayout() {
  const { workspaceId } = useParams();
  const session = useSession();

  if (session.isPending) return <LoadingState label="Opening your workspace" />;
  if (session.isError) return <ErrorState error={session.error} onRetry={() => void session.refetch()} />;
  if (!session.data) return <Navigate to="/app/login" replace />;

  const workspace = session.data.workspaces.find((candidate) => candidate.id === workspaceId);
  if (!workspace) return <Navigate to="/app" replace />;

  return (
    <WorkspaceContext value={workspace}>
      <div className={styles.layout}>
        <Sidebar session={session.data} />
        <main className={styles.main} id="main">
          <Outlet />
        </main>
      </div>
    </WorkspaceContext>
  );
}

/** /app: send the user to their first workspace, or to sign in. */
export function SessionHome() {
  const session = useSession();
  if (session.isPending) return <LoadingState />;
  if (session.isError) return <ErrorState error={session.error} onRetry={() => void session.refetch()} />;
  if (!session.data) return <Navigate to="/app/login" replace />;
  const first = session.data.workspaces[0];
  if (!first) return <ErrorState error={new Error("Your account isn\u2019t in a workspace yet. Ask a workspace owner for an invite link, then open it to join.")} />;
  return <Navigate to={`/app/${encodeURIComponent(first.id)}`} replace />;
}
