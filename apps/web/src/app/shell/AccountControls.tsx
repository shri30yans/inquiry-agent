import { useNavigate } from "react-router";
import { Building2, Check, ChevronDown, LogOut, Moon, Monitor, Sun, Users } from "lucide-react";
import { toast } from "sonner";
import { NotificationsMenu } from "@/features/notifications/NotificationsMenu";
import { useLogout, useSelectAccount } from "@/features/session/useSession";
import { roleLabels, type Session, type Workspace } from "@/features/session/api";
import { usePresenceStatus, useTeamPresence, type PresenceStatus } from "@/features/team/presence";
import { useTheme, type Theme } from "@/shared/lib/theme";
import { initials } from "@/shared/lib/format";
import { Button } from "@/shared/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuSeparator,
  DropdownMenuSub,
  DropdownMenuSubContent,
  DropdownMenuSubTrigger,
  DropdownMenuTrigger,
} from "@/shared/ui/dropdown-menu";

const themes: { value: Theme; label: string; icon: typeof Monitor }[] = [
  { value: "system", label: "System", icon: Monitor },
  { value: "light", label: "Light", icon: Sun },
  { value: "dark", label: "Dark", icon: Moon },
];

export function WorkspaceMenu({ session }: { session: Session }) {
  const selectAccount = useSelectAccount();
  const accounts = session.workspaces.length ? session.workspaces : [session.account];
  const activeRole = roleLabels[session.account.role];
  if (accounts.length < 2) {
    return <div className="grid min-w-0" aria-label="Current workspace"><span className="truncate text-sm font-semibold">{session.account.name}</span><span className="text-xs text-muted-foreground">{activeRole}</span></div>;
  }
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button variant="ghost" className="h-auto min-w-0 justify-start gap-2 px-2 py-1.5 text-left">
          <Building2 size={17} className="shrink-0 text-muted-foreground" aria-hidden />
          <span className="grid min-w-0"><span className="truncate text-sm font-semibold">{session.account.name}</span><span className="text-xs text-muted-foreground">{activeRole}</span></span>
          <ChevronDown size={15} className="shrink-0" aria-hidden />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="start" className="w-64">
        <DropdownMenuLabel>Switch workspace</DropdownMenuLabel>
        {accounts.map((account) => <DropdownMenuItem key={account.id} disabled={selectAccount.isPending || account.id === session.account.id} onSelect={() => {
          selectAccount.mutate({ accountId: account.id }, { onError: () => { toast.error("Workspace could not be changed."); } });
        }}>
          <span className="grid min-w-0 flex-1"><span className="truncate">{account.name}</span><span className="text-xs text-muted-foreground">{roleLabels[account.role]}</span></span>
          {account.id === session.account.id ? <Check size={15} aria-label="Current workspace" /> : null}
        </DropdownMenuItem>)}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

export function AccountControls({ session }: { session: Session }) {
  return (
    <div className="flex shrink-0 items-center gap-2">
      <AvailabilityControl userId={session.user.id} />
      <NotificationsMenu />
      <AccountMenu account={session.account} user={session.user} />
    </div>
  );
}

function AvailabilityControl({ userId }: { userId: string }) {
  const presence = useTeamPresence();
  const setPresence = usePresenceStatus();
  const current = presence.data?.find((member) => member.user_id === userId);
  const status: PresenceStatus = current?.status ?? "away";
  const label = status === "available" ? "Available" : "Away";

  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button variant="outline" size="sm" className="gap-2" disabled={!current || setPresence.isPending} aria-label={`Availability: ${label}`}>
          <span className={`size-2 rounded-full ${status === "available" ? "bg-success" : "bg-muted-foreground"}`} aria-hidden />
          <span className="hidden sm:inline">{label}</span>
          <ChevronDown size={14} aria-hidden />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-44">
        <DropdownMenuLabel>Availability</DropdownMenuLabel>
        <DropdownMenuRadioGroup value={status} onValueChange={(value) => {
          if (value !== "available" && value !== "away") return;
          setPresence.mutate(value, { onError: () => { toast.error("Availability could not be updated."); } });
        }}>
          <DropdownMenuRadioItem value="available">Available</DropdownMenuRadioItem>
          <DropdownMenuRadioItem value="away">Away</DropdownMenuRadioItem>
        </DropdownMenuRadioGroup>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

function AccountMenu({ account, user }: { account: Workspace; user: Session["user"] }) {
  const navigate = useNavigate();
  const logout = useLogout();
  const { theme, setTheme } = useTheme();

  function signOut() {
    logout.mutate(undefined, {
      onSuccess: () => { void navigate("/app/login", { replace: true }); },
      onError: (error) => { toast.error(error instanceof Error ? error.message : "Unable to sign out."); },
    });
  }

  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button variant="ghost" size="icon" className="rounded-full" aria-label={`Open account menu for ${user.name}`}>
          <span className="grid size-8 place-items-center rounded-full bg-muted text-xs font-semibold" aria-hidden="true">{initials(user.name)}</span>
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-60">
        <DropdownMenuLabel className="grid gap-1">
          <span className="truncate">{user.name}</span>
          <span className="truncate text-xs font-normal text-muted-foreground">{roleLabels[account.role]}</span>
        </DropdownMenuLabel>
        <DropdownMenuSeparator />
        <DropdownMenuItem onSelect={() => { void navigate("/app/settings/team"); }}><Users size={16} aria-hidden />Team settings</DropdownMenuItem>
        <DropdownMenuSub>
          <DropdownMenuSubTrigger><Monitor size={16} aria-hidden />Appearance</DropdownMenuSubTrigger>
          <DropdownMenuSubContent>
            <DropdownMenuRadioGroup value={theme} onValueChange={(value) => {
              if (value === "system" || value === "light" || value === "dark") setTheme(value);
            }}>
              {themes.map(({ value, label, icon: Icon }) => <DropdownMenuRadioItem key={value} value={value}><Icon size={16} aria-hidden />{label}</DropdownMenuRadioItem>)}
            </DropdownMenuRadioGroup>
          </DropdownMenuSubContent>
        </DropdownMenuSub>
        <DropdownMenuSeparator />
        <DropdownMenuItem disabled={logout.isPending} onSelect={signOut}><LogOut size={16} aria-hidden />{logout.isPending ? "Signing out…" : "Sign out"}</DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
