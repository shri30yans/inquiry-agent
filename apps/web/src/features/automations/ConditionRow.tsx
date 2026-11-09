import { Trash2 } from "lucide-react";
import type { ReactNode } from "react";
import { Button } from "@/shared/ui/button";
import { Input } from "@/shared/ui/input";
import { Label } from "@/shared/ui/label";
import { LIMITS, type Condition, type ConditionField, type ConditionOp } from "./definition";
import { fieldLabels } from "./describe";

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
    <li className="grid items-end gap-3 rounded-lg border border-border p-3 sm:grid-cols-[1fr_1fr_1.3fr_auto]">
      <Field label={`Condition ${number} field`} id={`condition-field-${condition.key}`}><select id={`condition-field-${condition.key}`} value={condition.field} onChange={(event) => { onChange({ ...condition, field: event.target.value as ConditionField }); }} className="h-10 w-full rounded-md border border-input bg-background px-3 text-sm focus-visible:outline-none focus-visible:ring-[3px] focus-visible:ring-ring">
        {(Object.keys(fieldLabels) as ConditionField[]).map((field) => (
          <option key={field} value={field}>
            {fieldLabels[field]}
          </option>
        ))}
      </select></Field>
      <Field label="Comparison" id={`condition-op-${condition.key}`}><select id={`condition-op-${condition.key}`} value={condition.op} onChange={(event) => { onChange({ ...condition, op: event.target.value as ConditionOp }); }} className="h-10 w-full rounded-md border border-input bg-background px-3 text-sm focus-visible:outline-none focus-visible:ring-[3px] focus-visible:ring-ring">
        {(Object.keys(opLabels) as ConditionOp[]).map((op) => (
          <option key={op} value={op}>
            {opLabels[op]}
          </option>
        ))}
      </select></Field>
      <Field label="Text" id={`condition-value-${condition.key}`} error={error}><Input
        id={`condition-value-${condition.key}`} value={condition.value}
        maxLength={LIMITS.conditionValue}
        placeholder={condition.field === "subject" ? "Invoice" : "refund"}
        onChange={(event) => { onChange({ ...condition, value: event.target.value }); }}
      /></Field>
      <Button type="button" size="icon" variant="ghost" aria-label={removable ? `Remove condition ${number}` : `Condition ${number} is needed by the otherwise actions`}
        disabled={!removable}
        onClick={onRemove}
      ><Trash2 size={16} aria-hidden /></Button>
    </li>
  );
}
function Field({ label, id, error, children }: { label: string; id: string; error?: string; children: ReactNode }) { return <div className="grid gap-2"><Label htmlFor={id}>{label}</Label>{children}{error ? <p role="alert" className="text-sm text-destructive">{error}</p> : null}</div>; }
