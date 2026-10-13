import {
  actionsIn,
  createAction,
  LIMITS,
  MESSAGE_CHANNELS,
  nextKey,
  type Action,
  type Branch,
  type Condition,
  type DraftDefinition,
  type MatchMode,
  type MessageChannel,
} from "./definition";

/** Everything the editor saves: the automation's name, description and rule. */
export interface AutomationDraft {
  name: string;
  description: string;
  definition: DraftDefinition;
}

export type DraftChange =
  | { type: "setName"; value: string }
  | { type: "setDescription"; value: string }
  | { type: "toggleChannel"; channel: MessageChannel }
  | { type: "setMatchMode"; value: MatchMode }
  | { type: "addCondition" }
  | { type: "updateCondition"; condition: Condition }
  | { type: "removeCondition"; key: string }
  | { type: "addAction"; branch: Branch }
  | { type: "updateAction"; branch: Branch; action: Action }
  | { type: "removeAction"; branch: Branch; key: string }
  | { type: "moveAction"; branch: Branch; key: string; offset: -1 | 1 };

export function draftReducer(draft: AutomationDraft, change: DraftChange): AutomationDraft {
  switch (change.type) {
    case "setName":
      return { ...draft, name: change.value };
    case "setDescription":
      return { ...draft, description: change.value };
    default: {
      const definition = definitionReducer(draft.definition, change);
      return definition === draft.definition ? draft : { ...draft, definition };
    }
  }
}

function definitionReducer(definition: DraftDefinition, change: DraftChange): DraftDefinition {
  switch (change.type) {
    case "toggleChannel":
      return { ...definition, trigger: { ...definition.trigger, channels: toggleChannel(definition.trigger.channels, change.channel) } };
    case "setMatchMode":
      return { ...definition, match_mode: change.value };
    case "addCondition":
      if (definition.conditions.length >= LIMITS.conditions) return definition;
      return {
        ...definition,
        conditions: [
          ...definition.conditions,
          { key: nextKey("condition_", definition.conditions.map((item) => item.key)), field: "message_body", op: "contains", value: "" },
        ],
      };
    case "updateCondition":
      return { ...definition, conditions: definition.conditions.map((item) => (item.key === change.condition.key ? change.condition : item)) };
    case "removeCondition":
      if (!canRemoveCondition(definition)) return definition;
      return { ...definition, conditions: definition.conditions.filter((item) => item.key !== change.key) };
    case "addAction":
      return addAction(definition, change.branch);
    case "updateAction":
      return withActions(definition, change.branch, (actions) => actions.map((item) => (item.key === change.action.key ? change.action : item)));
    case "removeAction":
      if (!canRemoveAction(definition, change.branch)) return definition;
      return withActions(definition, change.branch, (actions) => actions.filter((item) => item.key !== change.key));
    case "moveAction":
      return withActions(definition, change.branch, (actions) => move(actions, change.key, change.offset));
    default:
      return definition;
  }
}

/** The last condition cannot go while an else branch depends on it. */
export function canRemoveCondition(definition: DraftDefinition): boolean {
  return definition.conditions.length > 1 || definition.else_actions.length === 0;
}

/** The then branch always keeps at least one action; the else branch may be empty. */
export function canRemoveAction(definition: DraftDefinition, branch: Branch): boolean {
  return branch === "else" || definition.actions.length > 1;
}

/** An else branch only makes sense when there is something that can fail to match. */
export function canAddAction(definition: DraftDefinition, branch: Branch): boolean {
  if (actionsIn(definition, branch).length >= LIMITS.actionsPerBranch) return false;
  return branch === "then" || definition.conditions.length > 0;
}

function addAction(definition: DraftDefinition, branch: Branch): DraftDefinition {
  if (!canAddAction(definition, branch)) return definition;
  const used = [...definition.actions, ...definition.else_actions].map((item) => item.key);
  const action = createAction("assign_conversation", nextKey(`${branch}_action_`, used));
  return withActions(definition, branch, (actions) => [...actions, action]);
}

function withActions(definition: DraftDefinition, branch: Branch, update: (actions: Action[]) => Action[]): DraftDefinition {
  const current = actionsIn(definition, branch);
  const next = update(current);
  if (next === current) return definition;
  return branch === "then" ? { ...definition, actions: next } : { ...definition, else_actions: next };
}

function move<T extends { key: string }>(items: T[], key: string, offset: -1 | 1): T[] {
  const from = items.findIndex((item) => item.key === key);
  const to = from + offset;
  const moving = items[from];
  const displaced = items[to];
  if (from < 0 || !moving || !displaced) return items;
  const next = [...items];
  next[from] = displaced;
  next[to] = moving;
  return next;
}

/** Toggles one channel, keeping channels in their canonical order. */
function toggleChannel(channels: MessageChannel[], channel: MessageChannel): MessageChannel[] {
  const selected = new Set(channels);
  if (selected.has(channel)) selected.delete(channel);
  else selected.add(channel);
  return MESSAGE_CHANNELS.filter((item) => selected.has(item));
}
