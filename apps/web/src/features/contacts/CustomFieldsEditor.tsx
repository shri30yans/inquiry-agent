import { useId } from "react";
import { Plus, X } from "lucide-react";
import { Button, IconButton } from "@/shared/ui/Button";
import { MAX_FIELDS, newRow, type FieldRow } from "./customFields";
import styles from "./CustomFieldsEditor.module.css";

interface CustomFieldsEditorProps {
  rows: FieldRow[];
  error: string | undefined;
  onChange: (rows: FieldRow[]) => void;
}

/** Name and value pairs such as "Plan: Gold" or "Account manager: Priya". */
export function CustomFieldsEditor({ rows, error, onChange }: CustomFieldsEditorProps) {
  const errorId = useId();
  const update = (id: number, change: Partial<FieldRow>) => {
    onChange(rows.map((row) => (row.id === id ? { ...row, ...change } : row)));
  };

  return (
    <fieldset className={styles.fieldset} aria-describedby={error ? errorId : undefined}>
      <legend className={styles.legend}>Custom fields</legend>
      {rows.length === 0 ? <p className={styles.hint}>Record details your team needs, such as a plan, an account number or a renewal month.</p> : null}
      {rows.map((row, index) => (
        <div key={row.id} className={styles.row}>
          <label className="visually-hidden" htmlFor={`field-name-${row.id}`}>
            Field {index + 1} name
          </label>
          <input
            id={`field-name-${row.id}`}
            className={styles.control}
            value={row.name}
            maxLength={64}
            placeholder="Name, e.g. Plan"
            onChange={(event) => { update(row.id, { name: event.target.value }); }}
          />
          <label className="visually-hidden" htmlFor={`field-value-${row.id}`}>
            Field {index + 1} value
          </label>
          <input
            id={`field-value-${row.id}`}
            className={styles.control}
            value={row.text}
            placeholder="Value, e.g. Gold"
            onChange={(event) => { update(row.id, { text: event.target.value }); }}
          />
          <IconButton label={`Remove field ${index + 1}`} onClick={() => { onChange(rows.filter((item) => item.id !== row.id)); }}>
            <X size={16} aria-hidden />
          </IconButton>
        </div>
      ))}
      {error ? (
        <p id={errorId} className={styles.error} role="alert">
          {error}
        </p>
      ) : null}
      <div>
        <Button size="sm" icon={<Plus size={14} aria-hidden />} disabled={rows.length >= MAX_FIELDS} onClick={() => { onChange([...rows, newRow()]); }}>
          Add field
        </Button>
      </div>
    </fieldset>
  );
}
