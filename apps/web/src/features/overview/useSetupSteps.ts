import { useChannels } from "@/features/channels/api";
import { useAssistantStatus, useAutomationStatus, useKnowledgeStatus, useRuleSummaries } from "./api";
import { setupSteps, type SetupStep } from "./home";

export type SetupState =
  | { status: "pending" }
  | { status: "error"; error: unknown; retry: () => void }
  | { status: "ready"; steps: SetupStep[] };

/** Loads everything the setup checklist depends on and derives its steps. */
export function useSetupSteps(): SetupState {
  const queries = {
    channels: useChannels(),
    assistant: useAssistantStatus(),
    knowledge: useKnowledgeStatus(),
    rules: useRuleSummaries(),
    automations: useAutomationStatus(),
  };
  const all = Object.values(queries);
  const failed = all.filter((query) => query.isError);
  if (failed.length > 0) {
    return {
      status: "error",
      error: failed[0]?.error,
      retry: () => {
        for (const query of failed) void query.refetch();
      },
    };
  }
  const { channels, assistant, knowledge, rules, automations } = queries;
  if (!channels.data || !assistant.data || !knowledge.data || !rules.data || !automations.data) return { status: "pending" };
  return {
    status: "ready",
    steps: setupSteps({ channels: channels.data, assistant: assistant.data, knowledge: knowledge.data, rules: rules.data, automations: automations.data }),
  };
}
