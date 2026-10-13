import { statusTabs } from "../labels";
import type { StatusFilter } from "../filters";
import styles from "./StatusTabs.module.css";

interface StatusTabsProps {
  value: StatusFilter;
  onChange: (status: StatusFilter) => void;
}

/** Narrows the list to one conversation status. "All" excludes archived conversations, as the API does. */
export function StatusTabs({ value, onChange }: StatusTabsProps) {
  return (
    <div className={styles.tabs} role="group" aria-label="Conversation status">
      {statusTabs.map((tab) => (
        <button
          key={tab.value}
          type="button"
          className={styles.tab}
          aria-pressed={tab.value === value}
          onClick={() => {
            onChange(tab.value);
          }}
        >
          {tab.label}
        </button>
      ))}
    </div>
  );
}
