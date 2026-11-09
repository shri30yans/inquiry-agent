import { Plus } from "lucide-react";
import { Button } from "@/shared/ui/button";
import { LIMITS, type DraftDefinition, type MatchMode } from "./definition";
import { matchModeLabels } from "./describe";
import { canRemoveCondition, type DraftChange } from "./draftReducer";
import { ConditionRow } from "./ConditionRow";
import { RuleSection } from "./RuleSection";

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
        <div className="grid max-w-sm gap-2"><label htmlFor={`${id}-match`} className="text-sm font-medium">Match when</label>
          <select id={`${id}-match`} className="h-10 rounded-md border border-input bg-background px-3 text-sm focus-visible:outline-none focus-visible:ring-[3px] focus-visible:ring-ring" value={definition.match_mode} onChange={(event) => { dispatch({ type: "setMatchMode", value: event.target.value as MatchMode }); }}>
            {(["all", "any"] as const).map((mode) => (
              <option key={mode} value={mode}>
                {matchModeLabels[mode]} match
              </option>
            ))}
          </select>
        </div>
      ) : null}
      {conditions.length ? (
        <ol className="grid gap-3">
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
      {!removable ? <p className="text-xs text-muted-foreground">Remove the “otherwise” actions before removing the last condition.</p> : null}
      <div>
        <Button type="button" size="sm" variant="ghost" disabled={full} onClick={() => { dispatch({ type: "addCondition" }); }}><Plus size={15} aria-hidden />
          Add condition
        </Button>
        {full ? <span className="text-xs text-muted-foreground"> Up to {LIMITS.conditions} conditions.</span> : null}
      </div>
    </RuleSection>
  );
}
