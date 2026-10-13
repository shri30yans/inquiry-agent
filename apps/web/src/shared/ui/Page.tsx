import type { ReactNode } from "react";
import styles from "./Page.module.css";

interface PageProps {
  title: string;
  description?: ReactNode;
  actions?: ReactNode;
  children: ReactNode;
  /** Full-bleed pages (inbox) manage their own padding and scrolling. */
  layout?: "padded" | "full";
}

/** The standard frame for a workspace screen: one h1, an optional summary and actions. */
export function Page({ title, description, actions, children, layout = "padded" }: PageProps) {
  if (layout === "full") {
    return (
      <div className={styles.full}>
        <h1 className="visually-hidden">{title}</h1>
        {children}
      </div>
    );
  }
  return (
    <div className={styles.page}>
      <header className={styles.header}>
        <div>
          <h1 className={styles.title}>{title}</h1>
          {description ? <p className={styles.description}>{description}</p> : null}
        </div>
        {actions ? <div className={styles.actions}>{actions}</div> : null}
      </header>
      {children}
    </div>
  );
}

interface PanelProps {
  title?: string;
  description?: ReactNode;
  actions?: ReactNode;
  children: ReactNode;
}

/** A bordered section within a page. */
export function Panel({ title, description, actions, children }: PanelProps) {
  return (
    <section className={styles.panel}>
      {title ? (
        <header className={styles.panelHeader}>
          <div className={styles.panelHeading}>
            <h2 className={styles.panelTitle}>{title}</h2>
            {description ? <p className={styles.panelDescription}>{description}</p> : null}
          </div>
          {actions ? <div className={styles.panelActions}>{actions}</div> : null}
        </header>
      ) : null}
      {children}
    </section>
  );
}
