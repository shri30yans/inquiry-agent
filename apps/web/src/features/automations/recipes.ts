import { createAction, DEFINITION_SCHEMA, type Action, type MessageChannel } from "./definition";
import type { AutomationDraft } from "./draftReducer";

export interface Recipe {
  id: string;
  label: string;
  summary: string;
  build: (channels: MessageChannel[]) => AutomationDraft;
}

function containsRule(name: string, description: string, word: string, channels: MessageChannel[], action: Action): AutomationDraft {
  return {
    name,
    description,
    definition: {
      schema: DEFINITION_SCHEMA,
      trigger: { type: "inbound_message", channels },
      match_mode: "all",
      conditions: [{ key: "condition_1", field: "message_body", op: "contains", value: word }],
      actions: [action],
      else_actions: [],
    },
  };
}

/** Editable starting points. None of them runs until it is saved and published. */
export const recipes: readonly Recipe[] = [
  {
    id: "urgent",
    label: "Escalate urgent messages",
    summary: "Messages that mention “urgent” are flagged for attention with a one-hour response target.",
    build: (channels) =>
      containsRule("Escalate urgent messages", "Flag messages that say they are urgent.", "urgent", channels, {
        key: "then_action_1",
        type: "escalate_conversation",
        reason: "Customer says the issue is urgent",
        sla_minutes: 60,
      }),
  },
  {
    id: "billing",
    label: "Route billing questions",
    summary: "Messages that mention “billing” are assigned to the teammate you choose.",
    build: (channels) => containsRule("Route billing questions", "Send billing questions to the right person.", "billing", channels, createAction("assign_conversation", "then_action_1")),
  },
  {
    id: "pricing",
    label: "Create leads from pricing inquiries",
    summary: "Messages that mention “pricing” open a lead in the pipeline.",
    build: (channels) =>
      containsRule("Create leads from pricing inquiries", "Track pricing questions as sales opportunities.", "pricing", channels, {
        key: "then_action_1",
        type: "create_lead",
        title: "Pricing inquiry",
      }),
  },
];
