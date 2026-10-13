import { Check, X } from "lucide-react";
import type { ConditionResult } from "./api";
import { describeCondition } from "./describe";
import styles from "./ConditionResults.module.css";

/** Each condition with whether it passed and the text it was compared against. */
export function ConditionResults({ conditions }: { conditions: ConditionResult[] }) {
  return (
    <ul className={styles.list}>
      {conditions.map((condition) => (
        <li key={condition.key} className={styles.item}>
          <span className={condition.passed ? styles.passed : styles.failed}>
            {condition.passed ? <Check size={15} aria-hidden /> : <X size={15} aria-hidden />}
            {condition.passed ? "Passed" : "Did not pass"}
          </span>
          <span>{describeCondition(condition)}</span>
          {condition.actual ? <span className={styles.actual}>Compared with: “{condition.actual}”</span> : <span className={styles.actual}>Compared with empty text</span>}
        </li>
      ))}
    </ul>
  );
}
