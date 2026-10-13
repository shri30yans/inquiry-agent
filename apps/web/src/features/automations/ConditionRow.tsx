import { Trash2 } from "lucide-react";
import { IconButton } from "@/shared/ui/Button";
import { SelectField, TextField } from "@/shared/ui/Field";
import { LIMITS, type Condition, type ConditionField, type ConditionOp } from "./definition";
import { fieldLabels } from "./describe";
import styles from "./EditorParts.module.css";

interface ConditionRowProps {
  index: number;
  condition: Condition;
  error: string | undefined;
  removable: boolean;
  onChange: (condition: Condition) => void;
  onRemove: () => void;
}

const opLabels: Record<ConditionOp, string> = { contains: "contains", equals: "is exactly" };

export function ConditionRow({ index, condition, error, removable, onChange, onRemove }: ConditionRowProps) {
  const number = index + 1;
  return (
    <li className={styles.conditionRow}>
      <SelectField label={`Condition ${number} field`} value={condition.field} onChange={(event) => { onChange({ ...condition, field: event.target.value as ConditionField }); }}>
        {(Object.keys(fieldLabels) as ConditionField[]).map((field) => (
          <option key={field} value={field}>
            {fieldLabels[field]}
          </option>
        ))}
      </SelectField>
      <SelectField label="Comparison" value={condition.op} onChange={(event) => { onChange({ ...condition, op: event.target.value as ConditionOp }); }}>
        {(Object.keys(opLabels) as ConditionOp[]).map((op) => (
          <option key={op} value={op}>
            {opLabels[op]}
          </option>
        ))}
      </SelectField>
      <TextField
        label="Text"
        value={condition.value}
        maxLength={LIMITS.conditionValue}
        placeholder={condition.field === "subject" ? "Invoice" : "refund"}
        error={error}
        onChange={(event) => { onChange({ ...condition, value: event.target.value }); }}
      />
      <IconButton
        label={removable ? `Remove condition ${number}` : `Condition ${number} is needed by the otherwise actions`}
        className={styles.remove}
        disabled={!removable}
        onClick={onRemove}
      >
        <Trash2 size={16} aria-hidden />
      </IconButton>
    </li>
  );
}
