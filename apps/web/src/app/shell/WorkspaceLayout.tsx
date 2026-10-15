import { Link, Navigate, Outlet, useLocation, useParams } from "react-router";
import { Menu, X } from "lucide-react";
import { useEffect, useState } from "react";
import { useLogout, useSession } from "@/features/session/useSession";
import { accountPath, WorkspaceContext } from "@/features/session/workspace";
import { EmptyState, ErrorState, LoadingState } from "@/shared/ui/States";
import { NotificationsMenu } from "@/features/notifications/NotificationsMenu";
import { BrandMark } from "@/shared/ui/BrandMark";
import { Button, IconButton } from "@/shared/ui/Button";
import { navigation, settingsItem } from "../navigation";
import { Sidebar } from "./Sidebar";

/** The signed-in application shell resolves tenant scope from the session, never the URL. */
export function AccountLayout() {
  const session = useSession();
  const logout = useLogout();
  const [mobileNavOpen, setMobileNavOpen] = useState(false);
  const location = useLocation();

  useEffect(() => {
    if (!mobileNavOpen) return;
    function closeOnEscape(event: KeyboardEvent) {
      if (event.key === "Escape") setMobileNavOpen(false);
    }
    window.addEventListener("keydown", closeOnEscape);
    return () => { window.removeEventListener("keydown", closeOnEscape); };
  }, [mobileNavOpen]);

  if (session.isPending) return <LoadingState label="Opening your account" />;
  if (session.isError) return (
    <div className="grid justify-items-center gap-3 py-10">
      <ErrorState error={session.error} onRetry={() => void session.refetch()} />
      {logout.isError ? <ErrorState error={logout.error} /> : null}
      <Button variant="secondary" pending={logout.isPending} onClick={() => { logout.mutate(); }}>Sign out</Button>
    </div>
  );
  if (!session.data) return <Navigate to="/app/login" replace />;

  const account = session.data.account;
  const accountScope = { id: account.id, name: account.name, role: account.role };
  const sectionPath = location.pathname.split("/").slice(2).join("/");
  const allItems = [...navigation.flatMap((group) => group.items), settingsItem];
  const currentItem = allItems
    .filter((item) => (item.to === "" ? sectionPath === "" : sectionPath === item.to || sectionPath.startsWith(`${item.to}/`)))
    .sort((a, b) => b.to.length - a.to.length)[0];
  const pageLabel = currentItem?.label ?? (sectionPath.startsWith("settings/") ? "Settings" : "Account");
  const closeMobileNav = () => { setMobileNavOpen(false); };

  return (
    <WorkspaceContext value={accountScope}>
      <div className="grid h-dvh grid-cols-[256px_minmax(0,1fr)] overflow-hidden bg-background max-[900px]:grid-cols-1">
        <Sidebar account={accountScope} user={session.data.user} open={mobileNavOpen} onNavigate={closeMobileNav} />
        {mobileNavOpen ? <button aria-label="Close navigation" className="fixed inset-0 z-10 border-0 bg-slate-900/40" onClick={closeMobileNav} /> : null}
        <main className="flex min-h-0 min-w-0 flex-col overflow-hidden" id="main">
          <header className="z-[2] flex h-[62px] shrink-0 items-center justify-between gap-4 border-b border-border bg-white/95 px-[clamp(20px,3.2vw,48px)] max-[900px]:h-[58px] max-[900px]:px-4">
            <div className="flex min-w-0 items-center gap-3">
              <IconButton label={mobileNavOpen ? "Close navigation" : "Open navigation"} aria-expanded={mobileNavOpen} aria-controls="account-navigation" className="hidden max-[900px]:inline-grid" onClick={() => { setMobileNavOpen((open) => !open); }}>
                {mobileNavOpen ? <X size={18} aria-hidden /> : <Menu size={18} aria-hidden />}
              </IconButton>
              <Link className="hidden border-0 bg-transparent p-0 max-[900px]:block" to="/app" onClick={closeMobileNav} aria-label="Go to account home">
                <BrandMark />
              </Link>
              <span className="truncate text-muted-foreground max-[900px]:hidden">{account.name}</span>
              <span className="text-muted-foreground max-[900px]:hidden" aria-hidden>/</span>
              <span className="truncate text-sm font-semibold text-secondary-foreground">{pageLabel}</span>
            </div>
            <div className="flex min-w-0 items-center gap-3">
              <NotificationsMenu />
            </div>
          </header>
          <Outlet />
        </main>
      </div>
    </WorkspaceContext>
  );
}

/** Redirect only legacy URLs for the session's active account; never switch tenants implicitly. */
export function LegacyAccountRoute() {
  const { legacyWorkspaceId, "*": legacyPath = "" } = useParams();
  const location = useLocation();
  const session = useSession();
  const accountScope = session.data?.account;

  if (!legacyWorkspaceId || !UUID_PATTERN.test(legacyWorkspaceId)) return <EmptyState title="This page does not exist" description="The link may be out of date, or the item was removed." action={<Link to="/app">Go to Home</Link>} />;
  if (accountScope?.id === legacyWorkspaceId) {
    const target = `${accountPath(...legacyPath.split("/").filter(Boolean))}${location.search}${location.hash}`;
    return <Navigate to={target} replace />;
  }

  const belongsToAnotherAccount = session.data?.workspaces.some((workspace) => workspace.id === legacyWorkspaceId);
  if (belongsToAnotherAccount) {
    return <EmptyState title="This link belongs to a different account" description="Return to your current account to continue." action={<Link to="/app">Go to Home</Link>} />;
  }

  return <EmptyState title="This page does not exist" description="The link may be out of date, or the item was removed." action={<Link to="/app">Go to Home</Link>} />;
}

const UUID_PATTERN = /^[0-9a-f]{8}-[0-9a-f]{4}-[1-8][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i;
