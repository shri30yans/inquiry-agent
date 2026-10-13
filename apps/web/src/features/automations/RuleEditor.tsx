import type { Member } from "@/features/members/api";
import { ActionsSection } from "./ActionsSection";
import { ConditionsSection } from "./ConditionsSection";
import type { DraftDefinition, MessageChannel } from "./definition";
import type { DraftChange } from "./draftReducer";
import type { RulePart } from "./FlowMap";
import { TriggerSection } from "./TriggerSection";
import type { DraftIssues } from "./validation";

interface RuleEditorProps {
  definition: DraftDefinition;
  connected: MessageChannel[];
  members: Member[];
  issues: DraftIssues;
  dispatch: (change: DraftChange) => void;
  /** Element id for each part, so the rule map can move focus to it. */
  sectionId: (part: RulePart) => string;
}

/** The four parts of a rule, in the order they are evaluated. */
export function RuleEditor({ definition, connected, members, issues, dispatch, sectionId }: RuleEditorProps) {
  return (
    <>
      <TriggerSection id={sectionId("trigger")} channels={definition.trigger.channels} connected={connected} error={issues.channels} dispatch={dispatch} />
      <ConditionsSection id={sectionId("conditions")} definition={definition} errors={issues.conditions} dispatch={dispatch} />
      <ActionsSection id={sectionId("then")} branch="then" definition={definition} members={members} errors={issues.actions} dispatch={dispatch} />
      <ActionsSection id={sectionId("else")} branch="else" definition={definition} members={members} errors={issues.actions} dispatch={dispatch} />
    </>
  );
}
