import { Check, X } from "lucide-react";
import type { ConditionResult } from "./api";
import { describeCondition } from "./describe";

/** Each condition with whether it passed and the text it was compared against. */
export function ConditionResults({ conditions }: { conditions: ConditionResult[] }) {
  return (
    <ul className="grid gap-2">
      {conditions.map((condition) => (
        <li key={condition.key} className="grid gap-1 rounded-md border border-border p-3 sm:grid-cols-[auto_1fr] sm:gap-x-3">
          <span className={condition.passed ? "inline-flex items-center gap-1 text-sm font-medium text-primary" : "inline-flex items-center gap-1 text-sm font-medium text-destructive"}>
            {condition.passed ? <Check size={15} aria-hidden /> : <X size={15} aria-hidden />}
            {condition.passed ? "Passed" : "Did not pass"}
          </span>
          <span>{describeCondition(condition)}</span>
          {condition.actual ? <span className="text-xs text-muted-foreground">Compared with: “{condition.actual}”</span> : <span className="text-xs text-muted-foreground">Compared with empty text</span>}
        </li>
      ))}
    </ul>
  );
}
