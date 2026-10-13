import { Plus } from "lucide-react";
import { Button } from "@/shared/ui/Button";
import type { Member } from "@/features/members/api";
import { actionsIn, LIMITS, type Branch, type DraftDefinition } from "./definition";
import { canAddAction, canRemoveAction, type DraftChange } from "./draftReducer";
import { ActionCard } from "./ActionCard";
import { RuleSection } from "./RuleSection";
import styles from "./EditorParts.module.css";

interface ActionsSectionProps {
  branch: Branch;
  definition: DraftDefinition;
  members: Member[];
  errors: Record<string, string>;
  dispatch: (change: DraftChange) => void;
  id: string;
}

const copy = {
  then: { step: "3", title: "Then do this", empty: "" },
  else: { step: "4", title: "Otherwise (optional)", empty: "No actions: messages that don’t match are left alone." },
} as const;

export function ActionsSection({ branch, definition, members, errors, dispatch, id }: ActionsSectionProps) {
  const actions = actionsIn(definition, branch);
  const removable = canRemoveAction(definition, branch);
  const addable = canAddAction(definition, branch);
  const needsCondition = branch === "else" && definition.conditions.length === 0;
  const description = needsCondition
    ? "Add a condition first: without one, every message matches and there is nothing to do otherwise."
    : branch === "then"
      ? "These actions run in order when the message matches. If any action fails, none of them are applied."
      : "These actions run in order when the message does not match.";

  return (
    <RuleSection id={id} step={copy[branch].step} title={copy[branch].title} description={description}>
      {actions.length ? (
        <ol className={styles.stack}>
          {actions.map((action, index) => (
            <ActionCard
              key={action.key}
              branch={branch}
              action={action}
              index={index}
              count={actions.length}
              members={members}
              error={errors[action.key]}
              removable={removable}
              dispatch={dispatch}
            />
          ))}
        </ol>
      ) : needsCondition ? null : (
        <p className={styles.hint}>{copy[branch].empty}</p>
      )}
      {needsCondition ? null : (
        <div>
          <Button size="sm" variant="ghost" icon={<Plus size={15} aria-hidden />} disabled={!addable} onClick={() => { dispatch({ type: "addAction", branch }); }}>
            {branch === "then" ? "Add action" : "Add otherwise action"}
          </Button>
          {actions.length >= LIMITS.actionsPerBranch ? <span className={styles.hint}> Up to {LIMITS.actionsPerBranch} actions.</span> : null}
        </div>
      )}
    </RuleSection>
  );
}
