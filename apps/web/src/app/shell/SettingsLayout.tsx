import { NavLink, Outlet } from "react-router";
import { useWorkspacePath } from "@/features/session/workspace";
import { Page } from "@/shared/ui/Page";
import { settingsSections } from "../navigation";
import styles from "./SettingsLayout.module.css";

/** Workspace configuration, one section per tab. */
export function SettingsLayout() {
  const path = useWorkspacePath();
  return (
    <Page title="Settings" description="Connect channels and decide how Inquiry helps your team.">
      <div className={styles.layout}>
        <nav aria-label="Settings sections">
          <ul className={styles.tabs}>
            {settingsSections.map((section) => (
              <li key={section.to}>
                <NavLink to={path("settings", section.to)} className={({ isActive }) => [styles.tab, isActive ? styles.active : ""].join(" ")}>
                  <strong>{section.label}</strong>
                  <span>{section.description}</span>
                </NavLink>
              </li>
            ))}
          </ul>
        </nav>
        <div className={styles.content}>
          <Outlet />
        </div>
      </div>
    </Page>
  );
}
