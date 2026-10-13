import { useId, type ReactNode } from "react";
import { StatList } from "@/shared/ui/Stat";
import styles from "./MetricGroup.module.css";

interface MetricGroupProps {
  title: string;
  description: ReactNode;
  children: ReactNode;
}

/** A titled row of related metrics, each a Stat. */
export function MetricGroup({ title, description, children }: MetricGroupProps) {
  const headingId = useId();
  return (
    <section className={styles.group} aria-labelledby={headingId}>
      <header className={styles.header}>
        <h2 id={headingId} className={styles.title}>
          {title}
        </h2>
        <p className={styles.description}>{description}</p>
      </header>
      <StatList>{children}</StatList>
    </section>
  );
}
