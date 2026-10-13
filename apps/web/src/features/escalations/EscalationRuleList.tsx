import { Trash2 } from "lucide-react";
import { Badge } from "@/shared/ui/Badge";
import { IconButton } from "@/shared/ui/Button";
import type { EscalationRule } from "./api";
import { slaSummary } from "./ruleForm";
import styles from "./EscalationRuleList.module.css";

interface EscalationRuleListProps {
  rules: EscalationRule[];
  /** Present only for people who may delete rules. */
  onDelete?: (rule: EscalationRule) => void;
}

/** Rules in the order they are checked: highest priority first, then oldest. */
export function EscalationRuleList({ rules, onDelete }: EscalationRuleListProps) {
  return (
    <ol className={styles.list}>
      {rules.map((rule) => (
        <li key={rule.id} className={styles.rule}>
          <div className={styles.body}>
            <div className={styles.heading}>
              <strong>{rule.name}</strong>
              {rule.enabled ? null : <Badge>Disabled</Badge>}
            </div>
            <p className={styles.match}>
              Message contains <q>{rule.match_text}</q>
            </p>
            <p className={styles.meta}>
              <span>Priority {rule.priority}</span>
              <span>{rule.assignee_user_id ? `Assigns to ${rule.assignee_name || "a teammate"}` : "Keeps current assignee"}</span>
              <span>{slaSummary(rule.sla_minutes)}</span>
            </p>
          </div>
          {onDelete ? (
            <IconButton label={`Delete rule ${rule.name}`} onClick={() => { onDelete(rule); }}>
              <Trash2 size={16} aria-hidden />
            </IconButton>
          ) : null}
        </li>
      ))}
    </ol>
  );
}
