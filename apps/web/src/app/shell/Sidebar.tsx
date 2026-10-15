import { NavLink, useNavigate } from "react-router";
import { LogOut } from "lucide-react";
import type { Workspace } from "@/features/session/api";
import { useLogout } from "@/features/session/useSession";
import { accountPath } from "@/features/session/workspace";
import { BrandMark } from "@/shared/ui/BrandMark";
import { IconButton } from "@/shared/ui/Button";
import { initials } from "@/shared/lib/format";
import { errorText } from "@/shared/ui/States";
import { useToast } from "@/shared/ui/Toast";
import { navigation, settingsItem, type NavItem } from "../navigation";
import styles from "./Sidebar.module.css";

export function Sidebar({ account, user, open = false, onNavigate }: { account: Workspace; user: { name: string }; open?: boolean; onNavigate?: () => void }) {
  const navigate = useNavigate();
  const logout = useLogout();
  const toast = useToast();

  function signOut() {
    logout.mutate(undefined, {
      onSuccess: () => void navigate("/app/login", { replace: true }),
      onError: (error) => { toast.error(errorText(error)); },
    });
  }

  return (
    <nav id="account-navigation" className={[styles.sidebar, open ? styles.open : ""].filter(Boolean).join(" ")} aria-label="Primary navigation">
      <div className={styles.top}>
        <BrandMark />
      </div>

      <div className={styles.accountContext} aria-label="Current account">
        <span className={styles.accountAvatar} aria-hidden>
          {initials(account.name)}
        </span>
        <span className={styles.accountTitle}>{account.name}</span>
      </div>

      <div className={styles.groups}>
        {navigation.map((group) => (
          <div key={group.label} className={styles.group}>
            <h2 className={styles.groupLabel}>{group.label}</h2>
            <ul className={styles.list}>
              {group.items.map((item) => (
                <li key={item.to}>
                  <SidebarLink item={item} onNavigate={onNavigate} />
                </li>
              ))}
            </ul>
          </div>
        ))}
      </div>

      <div className={styles.footer}>
        <SidebarLink item={settingsItem} onNavigate={onNavigate} />
        <div className={styles.account}>
          <span className={styles.avatar} aria-hidden>
            {initials(user.name)}
          </span>
          <span className={styles.accountName}>
            <strong>{user.name}</strong>
            <span>{account.role}</span>
          </span>
          <IconButton label="Sign out" onClick={signOut} disabled={logout.isPending}>
            <LogOut size={16} aria-hidden />
          </IconButton>
        </div>
      </div>
    </nav>
  );
}

function SidebarLink({ item, onNavigate }: { item: NavItem; onNavigate?: () => void }) {
  const Icon = item.icon;
  return (
    <NavLink
      to={accountPath(item.to)}
      end={item.to === ""}
      onClick={onNavigate}
      className={({ isActive }) => [styles.link, isActive ? styles.active : ""].join(" ")}
    >
      <Icon size={17} aria-hidden />
      <span className={styles.linkLabel}>{item.label}</span>
    </NavLink>
  );
}
