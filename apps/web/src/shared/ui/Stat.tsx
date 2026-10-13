import type { ReactNode } from "react";
import styles from "./Stat.module.css";

interface StatListProps {
  /** Names the set when there is no visible heading, e.g. "Active escalations". */
  label?: string;
  children: ReactNode;
}

/** A responsive grid of Stat tiles, as one description list. */
export function StatList({ label, children }: StatListProps) {
  return (
    <dl className={styles.list} aria-label={label}>
      {children}
    </dl>
  );
}

interface StatProps {
  label: string;
  /** Pre-formatted; "—" when there is not enough data. */
  value: string;
  hint?: string;
  /** Colours the value when it needs attention. */
  tone?: "warning" | "danger" | undefined;
}

/** One headline figure. Render inside StatList. */
export function Stat({ label, value, hint, tone }: StatProps) {
  return (
    <div className={styles.stat} data-tone={tone}>
      <dt className={styles.label}>{label}</dt>
      <dd className={styles.value}>{value}</dd>
      {hint ? <dd className={styles.hint}>{hint}</dd> : null}
    </div>
  );
}
