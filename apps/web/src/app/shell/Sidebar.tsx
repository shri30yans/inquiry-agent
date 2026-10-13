import { NavLink, useNavigate } from "react-router";
import { LogOut } from "lucide-react";
import type { Session } from "@/features/session/api";
import { useLogout } from "@/features/session/useSession";
import { useWorkspace, workspacePath } from "@/features/session/workspace";
import { NotificationsMenu } from "@/features/notifications/NotificationsMenu";
import { BrandMark } from "@/shared/ui/BrandMark";
import { IconButton } from "@/shared/ui/Button";
import { initials } from "@/shared/lib/format";
import { navigation, settingsItem, type NavItem } from "../navigation";
import styles from "./Sidebar.module.css";

export function Sidebar({ session }: { session: Session }) {
  const workspace = useWorkspace();
  const navigate = useNavigate();
  const logout = useLogout();

  function signOut() {
    logout.mutate(undefined, { onSettled: () => void navigate("/app/login", { replace: true }) });
  }

  return (
    <nav className={styles.sidebar} aria-label="Workspace">
      <div className={styles.top}>
        <BrandMark />
        <NotificationsMenu />
      </div>

      <WorkspaceSwitcher session={session} />

      <div className={styles.groups}>
        {navigation.map((group) => (
          <div key={group.label} className={styles.group}>
            <h2 className={styles.groupLabel}>{group.label}</h2>
            <ul className={styles.list}>
              {group.items.map((item) => (
                <li key={item.to}>
                  <SidebarLink workspaceId={workspace.id} item={item} />
                </li>
              ))}
            </ul>
          </div>
        ))}
      </div>

      <div className={styles.footer}>
        <SidebarLink workspaceId={workspace.id} item={settingsItem} />
        <div className={styles.account}>
          <span className={styles.avatar} aria-hidden>
            {initials(session.user.name)}
          </span>
          <span className={styles.accountName}>
            <strong>{session.user.name}</strong>
            <span>{workspace.role}</span>
          </span>
          <IconButton label="Sign out" onClick={signOut} disabled={logout.isPending}>
            <LogOut size={16} aria-hidden />
          </IconButton>
        </div>
      </div>
    </nav>
  );
}

function SidebarLink({ workspaceId, item }: { workspaceId: string; item: NavItem }) {
  const Icon = item.icon;
  return (
    <NavLink
      to={workspacePath(workspaceId, item.to)}
      end={item.to === ""}
      className={({ isActive }) => [styles.link, isActive ? styles.active : ""].join(" ")}
    >
      <Icon size={17} aria-hidden />
      <span className={styles.linkLabel}>{item.label}</span>
    </NavLink>
  );
}

function WorkspaceSwitcher({ session }: { session: Session }) {
  const workspace = useWorkspace();
  const navigate = useNavigate();

  if (session.workspaces.length < 2) {
    return (
      <div className={styles.workspace}>
        <span className={styles.workspaceAvatar} aria-hidden>
          {initials(workspace.name)}
        </span>
        <span className={styles.workspaceName}>{workspace.name}</span>
      </div>
    );
  }

  return (
    <label className={styles.workspace}>
      <span className="visually-hidden">Workspace</span>
      <span className={styles.workspaceAvatar} aria-hidden>
        {initials(workspace.name)}
      </span>
      <select
        className={styles.workspaceSelect}
        value={workspace.id}
        onChange={(event) => void navigate(workspacePath(event.target.value))}
      >
        {session.workspaces.map((candidate) => (
          <option key={candidate.id} value={candidate.id}>
            {candidate.name}
          </option>
        ))}
      </select>
    </label>
  );
}
