import { ArrowDown, ArrowUp, Trash2 } from "lucide-react";
import type { Member } from "@/features/members/api";
import { IconButton } from "@/shared/ui/Button";
import { SelectField } from "@/shared/ui/Field";
import { ACTION_TYPES, changeActionType, type Action, type ActionType, type Branch } from "./definition";
import { actionTypeLabels } from "./describe";
import type { DraftChange } from "./draftReducer";
import { ActionFields } from "./ActionFields";
import styles from "./EditorParts.module.css";

interface ActionCardProps {
  branch: Branch;
  action: Action;
  index: number;
  count: number;
  members: Member[];
  error: string | undefined;
  removable: boolean;
  dispatch: (change: DraftChange) => void;
}

export function ActionCard({ branch, action, index, count, members, error, removable, dispatch }: ActionCardProps) {
  const label = `${branch === "then" ? "Action" : "Otherwise action"} ${index + 1}`;
  const update = (next: Action) => { dispatch({ type: "updateAction", branch, action: next }); };
  const moveBy = (offset: -1 | 1) => { dispatch({ type: "moveAction", branch, key: action.key, offset }); };

  return (
    <li className={styles.card}>
      <div className={styles.cardHeader}>
        <span className={styles.cardStep}>Step {index + 1}</span>
        <div className={styles.cardTools}>
          <IconButton label={`Move ${label.toLowerCase()} up`} disabled={index === 0} onClick={() => { moveBy(-1); }}>
            <ArrowUp size={16} aria-hidden />
          </IconButton>
          <IconButton label={`Move ${label.toLowerCase()} down`} disabled={index === count - 1} onClick={() => { moveBy(1); }}>
            <ArrowDown size={16} aria-hidden />
          </IconButton>
          <IconButton label={removable ? `Remove ${label.toLowerCase()}` : "A rule needs at least one action"} disabled={!removable} onClick={() => { dispatch({ type: "removeAction", branch, key: action.key }); }}>
            <Trash2 size={16} aria-hidden />
          </IconButton>
        </div>
      </div>
      <SelectField label={label} value={action.type} onChange={(event) => { update(changeActionType(action, event.target.value as ActionType)); }}>
        {ACTION_TYPES.map((type) => (
          <option key={type} value={type}>
            {actionTypeLabels[type]}
          </option>
        ))}
      </SelectField>
      <ActionFields action={action} members={members} onChange={update} />
      {error ? (
        <p className={styles.error} role="alert">
          {error}
        </p>
      ) : null}
    </li>
  );
}
