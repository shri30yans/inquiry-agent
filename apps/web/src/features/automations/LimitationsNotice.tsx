import { AlertTriangle } from "lucide-react";
import styles from "./LimitationsNotice.module.css";

/** Parts of a described goal that automations cannot do, reported with a generated draft. */
export function LimitationsNotice({ items }: { items: string[] }) {
  return (
    <aside className={styles.notice} aria-label="What this draft cannot do">
      <p className={styles.title}>
        <AlertTriangle size={16} aria-hidden /> Part of your request can’t be automated
      </p>
      <ul className={styles.list}>
        {items.map((item) => (
          <li key={item}>{item}</li>
        ))}
      </ul>
    </aside>
  );
}
