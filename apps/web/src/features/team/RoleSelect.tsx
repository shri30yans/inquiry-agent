import type { Role } from "@/features/session/api";
import { roleLabels } from "./api";
import styles from "./Team.module.css";

const roles: Role[] = ["agent", "admin", "owner"];

interface RoleSelectProps {
  label: string;
  value: Role;
  disabled?: boolean;
  onChange: (role: Role) => void;
}

/** Compact role picker for a table row; the visible label is the selected role. */
export function RoleSelect({ label, value, disabled, onChange }: RoleSelectProps) {
  return (
    <select
      className={styles.roleSelect}
      aria-label={label}
      value={value}
      disabled={disabled}
      onChange={(event) => {
        const next = roles.find((role) => role === event.target.value);
        if (next && next !== value) onChange(next);
      }}
    >
      {roles.map((role) => (
        <option key={role} value={role}>
          {roleLabels[role]}
        </option>
      ))}
    </select>
  );
}
