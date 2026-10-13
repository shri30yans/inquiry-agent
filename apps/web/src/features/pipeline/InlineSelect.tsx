import { useId, type ReactNode, type SelectHTMLAttributes } from "react";
import styles from "./InlineSelect.module.css";

interface InlineSelectProps extends Omit<SelectHTMLAttributes<HTMLSelectElement>, "id"> {
  /** Accessible name; hidden visually because the surrounding row gives context. */
  label: string;
  children: ReactNode;
}

/** A compact select for quick edits inside cards and table rows. */
export function InlineSelect({ label, children, className, ...select }: InlineSelectProps) {
  const id = useId();
  return (
    <span className={[styles.wrap, className].filter(Boolean).join(" ")}>
      <label htmlFor={id} className="visually-hidden">
        {label}
      </label>
      <select {...select} id={id} className={styles.select}>
        {children}
      </select>
    </span>
  );
}
