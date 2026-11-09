import { NavLink } from "react-router";
import { X } from "lucide-react";
import { Button } from "@/shared/ui/button";
import { Sidebar as PrimarySidebar, SidebarContent, SidebarFooter, SidebarHeader } from "@/shared/ui/sidebar";
import { accountPath } from "@/features/session/workspace";
import { navigation, settingsItem, type NavItem } from "../navigation";
import styles from "./Sidebar.module.css";

export function Sidebar({ open = false, mobileMoreOnly = false, onNavigate, onClose }: { open?: boolean; mobileMoreOnly?: boolean; onNavigate?: () => void; onClose?: () => void }) {
  return (
    <div className="relative h-dvh w-14 shrink-0 max-[900px]:h-0 max-[900px]:w-0">
      <PrimarySidebar
        id="account-navigation"
        aria-label="Primary navigation"
        data-open={open}
        className={[
          styles.sidebar,
          styles.rail,
          "max-[900px]:shadow-xl",
        ].join(" ")}
      >
        <SidebarHeader className="h-14 min-h-14 justify-between px-3">
          <NavLink to={accountPath()} onClick={onNavigate} className="flex min-w-0 items-center gap-2 text-sidebar-foreground no-underline" aria-label="Inquiry Today">
            <span className="grid size-8 shrink-0 place-items-center rounded-lg rounded-bl-sm bg-primary font-heading text-sm font-bold text-primary-foreground" aria-hidden="true">i</span>
            <span className={`${styles.label} font-heading text-lg font-semibold tracking-tight`}>Inquiry</span>
          </NavLink>
          {open ? <Button variant="ghost" size="icon" className="size-8 max-[900px]:inline-grid min-[901px]:hidden" aria-label="Close More menu" onClick={onClose}><X size={17} aria-hidden /></Button> : null}
        </SidebarHeader>

        <SidebarContent className={styles.content}>
          <ul className={styles.linkList}>
            {navigation.filter((item) => !open || !mobileMoreOnly || !["", "inbox", "people"].includes(item.to)).map((item) => <li key={item.to}><SidebarLink item={item} onNavigate={onNavigate} /></li>)}
          </ul>
        </SidebarContent>

        <SidebarFooter className={styles.footer}>
          <SidebarLink item={settingsItem} onNavigate={onNavigate} />
        </SidebarFooter>
      </PrimarySidebar>
    </div>
  );
}

function SidebarLink({ item, onNavigate }: { item: NavItem; onNavigate?: () => void }) {
  const Icon = item.icon;
  return (
    <NavLink
      to={accountPath(item.to)}
      end={item.to === ""}
      onClick={onNavigate}
      aria-label={item.label}
      className={[styles.link, "text-sm font-medium text-sidebar-foreground no-underline transition-colors hover:bg-sidebar-accent hover:text-accent-foreground focus-visible:outline-none focus-visible:ring-[3px] focus-visible:ring-ring [&.active]:bg-sidebar-accent [&.active]:text-accent-foreground"].join(" ")}
    >
      <span className={styles.icon} data-sidebar-icon><Icon size={18} aria-hidden /></span>
      <span className={styles.label}>{item.label}</span>
    </NavLink>
  );
}
