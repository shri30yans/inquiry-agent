import { Navigate, Outlet } from "react-router";
import { useEffect, useState } from "react";
import { useLogout, useSession } from "@/features/session/useSession";
import { WorkspaceContext } from "@/features/session/workspace";
import { ErrorState } from "@/shared/ui/error-state";
import { LoadingState } from "@/shared/ui/loading-state";
import { usePresenceHeartbeat } from "@/features/team/presence";
import { Button } from "@/shared/ui/button";
import { Sidebar } from "./Sidebar";
import { CommandPalette } from "../CommandPalette";
import { AccountControls, WorkspaceMenu } from "./AccountControls";
import { MobileTabBar } from "./MobileTabBar";

/** The signed-in application shell resolves tenant scope from the account session. */
export function AccountLayout() {
  const session = useSession();
  const logout = useLogout();
  const [mobileNavOpen, setMobileNavOpen] = useState(false);

  useEffect(() => {
    if (!mobileNavOpen) return;
    function closeOnEscape(event: KeyboardEvent) {
      if (event.key === "Escape") setMobileNavOpen(false);
    }
    function closeOnWideScreen() {
      if (window.innerWidth > 900) setMobileNavOpen(false);
    }
    window.addEventListener("keydown", closeOnEscape);
    window.addEventListener("resize", closeOnWideScreen);
    return () => { window.removeEventListener("keydown", closeOnEscape); window.removeEventListener("resize", closeOnWideScreen); };
  }, [mobileNavOpen]);

  if (session.isPending) return <LoadingState label="Opening your account" />;
  if (session.isError) return (
    <div className="grid justify-items-center gap-3 py-10">
      <ErrorState error={session.error} onRetry={() => void session.refetch()} />
      {logout.isError ? <ErrorState error={logout.error} /> : null}
      <Button variant="secondary" disabled={logout.isPending} onClick={() => { logout.mutate(); }}>{logout.isPending ? "Signing out…" : "Sign out"}</Button>
    </div>
  );
  if (!session.data) return <Navigate to="/app/login" replace />;

  const account = session.data.account;
  const accountScope = { id: account.id, name: account.name, role: account.role };
  const closeMobileNav = () => { setMobileNavOpen(false); };

  return (
    <WorkspaceContext value={accountScope}>
      <PresenceHeartbeat workspaceId={account.id} />
      <a href="#main" className="sr-only z-50 focus:not-sr-only focus:fixed focus:left-4 focus:top-4 focus:rounded-md focus:bg-background focus:px-4 focus:py-3 focus:text-foreground focus:ring-[3px] focus:ring-ring">Skip to main content</a>
      <div className="flex h-dvh min-w-0 overflow-hidden bg-background">
        <Sidebar open={mobileNavOpen} mobileMoreOnly onNavigate={closeMobileNav} onClose={closeMobileNav} />
        {mobileNavOpen ? <button type="button" aria-label="Close navigation" className="fixed inset-0 z-[25] border-0 bg-foreground/40 min-[901px]:hidden" onClick={closeMobileNav} /> : null}
        <main className="flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden pb-[calc(64px+env(safe-area-inset-bottom))] min-[901px]:pb-0" id="main" tabIndex={-1}>
          <header className="z-[2] flex h-[62px] shrink-0 items-center justify-between gap-4 border-b border-border bg-background/95 px-[clamp(20px,3.2vw,48px)] backdrop-blur max-[900px]:h-[58px] max-[900px]:px-4">
            <div className="flex min-w-0 items-center gap-3 max-[900px]:max-w-[35%]">
              <WorkspaceMenu session={session.data} />
            </div>
            <div className="flex min-w-0 items-center gap-3 max-[900px]:gap-1">
              <CommandPalette />
              <AccountControls session={session.data} />
            </div>
          </header>
          <Outlet />
        </main>
      </div>
      <MobileTabBar moreOpen={mobileNavOpen} onMore={() => { setMobileNavOpen((open) => !open); }} />
    </WorkspaceContext>
  );
}

function PresenceHeartbeat({ workspaceId }: { workspaceId: string }) {
  usePresenceHeartbeat(workspaceId);
  return null;
}
