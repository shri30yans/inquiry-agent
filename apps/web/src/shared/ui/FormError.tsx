import type { ReactNode } from "react";
import styles from "./FormError.module.css";

/** A problem with a whole form or action, announced as soon as it appears. Field-level errors belong on the field. */
export function FormError({ children }: { children: ReactNode }) {
  return (
    <p className={styles.error} role="alert">
      {children}
    </p>
  );
}
