import { useId, type ReactNode } from "react";
import { BrandMark } from "@/shared/ui/BrandMark";
import styles from "./AuthPage.module.css";

/** Shared layout for sign-in, invitations and account recovery. */
export function AuthFrame({ title, lead, children }: { title: string; lead: string; children?: ReactNode }) {
  const titleId = useId();
  return (
    <main className={styles.screen}>
      <section className={styles.card} aria-labelledby={titleId}>
        <a href="/" className={styles.brand} aria-label="Inquiry home"><BrandMark /></a>
        <h1 className={styles.title} id={titleId}>{title}</h1>
        <p className={styles.lead}>{lead}</p>
        {children}
      </section>
    </main>
  );
}
