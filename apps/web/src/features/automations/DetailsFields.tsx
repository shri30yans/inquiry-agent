import { TextField } from "@/shared/ui/Field";
import { LIMITS } from "./definition";
import type { AutomationDraft, DraftChange } from "./draftReducer";
import type { DraftIssues } from "./validation";
import styles from "./DetailsFields.module.css";

interface DetailsFieldsProps {
  draft: AutomationDraft;
  issues: DraftIssues;
  dispatch: (change: DraftChange) => void;
}

export function DetailsFields({ draft, issues, dispatch }: DetailsFieldsProps) {
  return (
    <div className={styles.fields}>
      <TextField
        label="Name"
        value={draft.name}
        maxLength={LIMITS.name}
        placeholder="Escalate urgent support messages"
        error={issues.name}
        onChange={(event) => { dispatch({ type: "setName", value: event.target.value }); }}
      />
      <TextField
        label="Description"
        value={draft.description}
        maxLength={LIMITS.description}
        placeholder="Optional: why this rule exists"
        error={issues.description}
        onChange={(event) => { dispatch({ type: "setDescription", value: event.target.value }); }}
      />
    </div>
  );
}
