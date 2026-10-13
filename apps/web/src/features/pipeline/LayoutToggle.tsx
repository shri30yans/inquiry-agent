import { KanbanSquare, List } from "lucide-react";
import type { Layout } from "./pipelineParams";
import styles from "./LayoutToggle.module.css";

interface LayoutToggleProps {
  layout: Layout;
  onChange: (layout: Layout) => void;
}

const OPTIONS = [
  { id: "board", label: "Board", icon: KanbanSquare },
  { id: "list", label: "List", icon: List },
] as const;

export function LayoutToggle({ layout, onChange }: LayoutToggleProps) {
  return (
    <div className={styles.toggle} role="group" aria-label="Layout">
      {OPTIONS.map(({ id, label, icon: Icon }) => (
        <button
          key={id}
          type="button"
          className={styles.option}
          aria-pressed={layout === id}
          onClick={() => {
            onChange(id);
          }}
        >
          <Icon size={15} aria-hidden />
          {label}
        </button>
      ))}
    </div>
  );
}
