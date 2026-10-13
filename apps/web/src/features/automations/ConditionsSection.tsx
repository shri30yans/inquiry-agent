import { Plus } from "lucide-react";
import { Button } from "@/shared/ui/Button";
import { SelectField } from "@/shared/ui/Field";
import { LIMITS, type DraftDefinition, type MatchMode } from "./definition";
import { matchModeLabels } from "./describe";
import { canRemoveCondition, type DraftChange } from "./draftReducer";
import { ConditionRow } from "./ConditionRow";
import { RuleSection } from "./RuleSection";
import styles from "./EditorParts.module.css";

interface ConditionsSectionProps {
  definition: DraftDefinition;
  errors: Record<string, string>;
  dispatch: (change: DraftChange) => void;
  id: string;
}

export function ConditionsSection({ definition, errors, dispatch, id }: ConditionsSectionProps) {
  const { conditions } = definition;
  const removable = canRemoveCondition(definition);
  const full = conditions.length >= LIMITS.conditions;
  return (
    <RuleSection
      id={id}
      step="2"
      title="If the message matches"
      description={conditions.length ? "Matching ignores upper and lower case." : "With no conditions, every new message on the chosen channels matches."}
    >
      {conditions.length > 1 ? (
        <div className={styles.narrow}>
          <SelectField label="Match when" value={definition.match_mode} onChange={(event) => { dispatch({ type: "setMatchMode", value: event.target.value as MatchMode }); }}>
            {(["all", "any"] as const).map((mode) => (
              <option key={mode} value={mode}>
                {matchModeLabels[mode]} match
              </option>
            ))}
          </SelectField>
        </div>
      ) : null}
      {conditions.length ? (
        <ol className={styles.stack}>
          {conditions.map((condition, index) => (
            <ConditionRow
              key={condition.key}
              index={index}
              condition={condition}
              error={errors[condition.key]}
              removable={removable}
              onChange={(next) => { dispatch({ type: "updateCondition", condition: next }); }}
              onRemove={() => { dispatch({ type: "removeCondition", key: condition.key }); }}
            />
          ))}
        </ol>
      ) : null}
      {!removable ? <p className={styles.hint}>Remove the “otherwise” actions before removing the last condition.</p> : null}
      <div>
        <Button size="sm" variant="ghost" icon={<Plus size={15} aria-hidden />} disabled={full} onClick={() => { dispatch({ type: "addCondition" }); }}>
          Add condition
        </Button>
        {full ? <span className={styles.hint}> Up to {LIMITS.conditions} conditions.</span> : null}
      </div>
    </RuleSection>
  );
}
