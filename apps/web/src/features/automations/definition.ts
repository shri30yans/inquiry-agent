/**
 * The inbound.v1 automation definition, mirroring internal/workflows/definition.go.
 * The server normalises and validates every definition; the limits below are
 * copied from that validation so the editor can explain problems before saving.
 */

export const DEFINITION_SCHEMA = "inbound.v1";

export type MessageChannel = "email" | "whatsapp" | "website";
export const MESSAGE_CHANNELS: readonly MessageChannel[] = ["email", "whatsapp", "website"];

export type MatchMode = "all" | "any";
export type ConditionField = "message_body" | "subject";
export type ConditionOp = "contains" | "equals";

export interface Condition {
  key: string;
  field: ConditionField;
  op: ConditionOp;
  value: string;
}

/** Assigns the conversation to an active member and marks it as taken over by a person. */
export interface AssignAction {
  key: string;
  type: "assign_conversation";
  user_id: string;
}

/** Marks the conversation as needing attention, optionally reassigning it and setting a response SLA. */
export interface EscalateAction {
  key: string;
  type: "escalate_conversation";
  reason: string;
  /** Minutes until the escalation is overdue; 0 or absent means no SLA. */
  sla_minutes?: number;
  user_id?: string;
}

/** Opens a pipeline lead for the conversation unless an open one already exists. */
export interface CreateLeadAction {
  key: string;
  type: "create_lead";
  title: string;
  user_id?: string;
}

export type Action = AssignAction | EscalateAction | CreateLeadAction;
export type ActionType = Action["type"];
export const ACTION_TYPES: readonly ActionType[] = ["assign_conversation", "escalate_conversation", "create_lead"];

export interface Trigger {
  type: "inbound_message";
  channels: MessageChannel[];
}

/** A definition as the server returns it: `conditions` may be null and `else_actions` omitted. */
export interface Definition {
  schema: typeof DEFINITION_SCHEMA;
  trigger: Trigger;
  match_mode: MatchMode;
  conditions: Condition[] | null;
  actions: Action[];
  else_actions?: Action[];
}

/** The editor's working copy, with every list present. It is also a valid request body. */
export interface DraftDefinition extends Omit<Definition, "conditions" | "else_actions"> {
  conditions: Condition[];
  else_actions: Action[];
}

export type Branch = "then" | "else";

export const LIMITS = {
  name: 140,
  description: 2000,
  goal: 2000,
  conditions: 8,
  conditionValue: 300,
  actionsPerBranch: 5,
  reason: 500,
  slaMinutes: 10080,
  leadTitle: 200,
} as const;

export function toDraftDefinition(definition: Definition): DraftDefinition {
  return {
    schema: DEFINITION_SCHEMA,
    trigger: { type: "inbound_message", channels: [...definition.trigger.channels] },
    match_mode: definition.match_mode,
    conditions: definition.conditions ? definition.conditions.map((condition) => ({ ...condition })) : [],
    actions: definition.actions.map((action) => ({ ...action })),
    else_actions: definition.else_actions ? definition.else_actions.map((action) => ({ ...action })) : [],
  };
}

/** A new action of the given type with the defaults a person most often keeps. */
export function createAction(type: ActionType, key: string, userId = ""): Action {
  switch (type) {
    case "assign_conversation":
      return { key, type, user_id: userId };
    case "escalate_conversation":
      return { key, type, reason: "Needs team attention", sla_minutes: 60, user_id: userId };
    case "create_lead":
      return { key, type, title: "New opportunity", user_id: userId };
  }
}

/** Switches an action's type, keeping its key and chosen teammate. */
export function changeActionType(action: Action, type: ActionType): Action {
  if (action.type === type) return action;
  return createAction(type, action.key, action.user_id ?? "");
}

/** Returns the first `<prefix><n>` key not already used. Keys must be unique across both branches. */
export function nextKey(prefix: string, used: Iterable<string>): string {
  const taken = new Set(used);
  let index = 1;
  while (taken.has(`${prefix}${index}`)) index += 1;
  return `${prefix}${index}`;
}

export function actionsIn(definition: DraftDefinition, branch: Branch): Action[] {
  return branch === "then" ? definition.actions : definition.else_actions;
}

export function blankDefinition(channels: MessageChannel[] = ["email"]): DraftDefinition {
  return {
    schema: DEFINITION_SCHEMA,
    trigger: { type: "inbound_message", channels },
    match_mode: "all",
    conditions: [],
    actions: [createAction("escalate_conversation", "then_action_1")],
    else_actions: [],
  };
}
