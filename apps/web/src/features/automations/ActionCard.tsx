import { ArrowDown, ArrowUp, Trash2 } from "lucide-react";
import type { Member } from "@/features/members/api";
import { Button } from "@/shared/ui/button";
import { ACTION_TYPES, changeActionType, type Action, type ActionType, type Branch } from "./definition";
import { actionTypeLabels } from "./describe";
import type { DraftChange } from "./draftReducer";
import { ActionFields } from "./ActionFields";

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
    <li className="grid gap-3 rounded-lg border border-border p-4">
      <div className="flex items-center justify-between gap-3">
        <span className="text-xs font-semibold uppercase tracking-wide text-muted-foreground">Step {index + 1}</span>
        <div className="flex gap-1">
          <Button type="button" size="icon" variant="ghost" aria-label={`Move ${label.toLowerCase()} up`} disabled={index === 0} onClick={() => { moveBy(-1); }}><ArrowUp size={16} aria-hidden /></Button>
          <Button type="button" size="icon" variant="ghost" aria-label={`Move ${label.toLowerCase()} down`} disabled={index === count - 1} onClick={() => { moveBy(1); }}><ArrowDown size={16} aria-hidden /></Button>
          <Button type="button" size="icon" variant="ghost" aria-label={removable ? `Remove ${label.toLowerCase()}` : "A rule needs at least one action"} disabled={!removable} onClick={() => { dispatch({ type: "removeAction", branch, key: action.key }); }}><Trash2 size={16} aria-hidden /></Button>
        </div>
      </div>
      <label className="grid gap-2 text-sm font-medium" htmlFor={`action-type-${action.key}`}>{label}<select id={`action-type-${action.key}`} className="h-10 rounded-md border border-input bg-background px-3 text-sm font-normal focus-visible:outline-none focus-visible:ring-[3px] focus-visible:ring-ring" value={action.type} onChange={(event) => { update(changeActionType(action, event.target.value as ActionType)); }}>
        {ACTION_TYPES.map((type) => (
          <option key={type} value={type}>
            {actionTypeLabels[type]}
          </option>
        ))}
      </select></label>
      <ActionFields action={action} members={members} onChange={update} />
      {error ? (
        <p className="text-sm text-destructive" role="alert">
          {error}
        </p>
      ) : null}
    </li>
  );
}
