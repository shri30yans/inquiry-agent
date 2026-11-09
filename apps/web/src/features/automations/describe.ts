import type { BadgeProps } from "@/shared/ui/badge";
import type { ActionTraceStatus, Evaluation, RunMode, RunStatus, WorkflowStatus } from "./api";
import type { Action, ActionType, Condition, ConditionField, MatchMode, MessageChannel } from "./definition";

/** Plain-language labels for automation rules, shared by the editor, map, simulation and history. */

export const channelLabels: Record<MessageChannel, string> = { email: "Email", whatsapp: "WhatsApp", website: "Website" };

export const actionTypeLabels: Record<ActionType, string> = {
  assign_conversation: "Assign the conversation",
  escalate_conversation: "Escalate for team attention",
  create_lead: "Create a pipeline lead",
};

export const fieldLabels: Record<ConditionField, string> = { message_body: "Message text", subject: "Email subject" };

export const matchModeLabels: Record<MatchMode, string> = { all: "all conditions", any: "any condition" };

export const workflowStatusLabels: Record<WorkflowStatus, string> = { draft: "Draft", active: "Active", paused: "Paused" };

export const workflowStatusTones: Record<WorkflowStatus, BadgeProps["variant"]> = { draft: "outline", active: "default", paused: "secondary" };

export const runStatusLabels: Record<RunStatus, string> = { completed: "Completed", skipped: "Skipped", failed: "Failed", running: "Running" };

export const runStatusTones: Record<RunStatus, BadgeProps["variant"]> = { completed: "default", skipped: "outline", failed: "destructive", running: "secondary" };

export const runModeLabels: Record<RunMode, string> = { live: "Incoming message", retry: "Manual retry", test: "Test" };

export const actionTraceLabels: Record<ActionTraceStatus, string> = { succeeded: "Done", failed: "Failed", rolled_back: "Rolled back" };

export const actionTraceTones: Record<ActionTraceStatus, BadgeProps["variant"]> = { succeeded: "default", failed: "destructive", rolled_back: "secondary" };

/** Looks up a teammate's display name; returns a neutral phrase for unknown ids. */
export type NameOf = (userId: string) => string;

export function channelList(channels: readonly MessageChannel[]): string {
  return channels.length ? channels.map((channel) => channelLabels[channel]).join(" and ") : "No channel selected";
}

export function describeCondition(condition: Pick<Condition, "field" | "op" | "value">): string {
  const verb = condition.op === "equals" ? "is exactly" : "contains";
  return `${fieldLabels[condition.field]} ${verb} “${condition.value}”`;
}

/** One sentence that says what an action will do, e.g. "Escalate: Refund request (respond within 1h)". */
export function describeAction(action: Action, nameOf: NameOf): string {
  const owner = action.user_id ? nameOf(action.user_id) : "";
  switch (action.type) {
    case "assign_conversation":
      return owner ? `Assign to ${owner}` : "Assign to a teammate (not chosen yet)";
    case "escalate_conversation": {
      const parts = [`Escalate: ${action.reason || "no reason given"}`];
      if (action.sla_minutes) parts.push(`respond within ${formatSla(action.sla_minutes)}`);
      if (owner) parts.push(`assign to ${owner}`);
      return parts.join(" · ");
    }
    case "create_lead":
      return `Create lead “${action.title || "untitled"}”${owner ? ` owned by ${owner}` : ""}`;
  }
}

export function formatSla(minutes: number): string {
  if (minutes < 60) return `${minutes} min`;
  if (minutes % (60 * 24) === 0) return `${minutes / (60 * 24)}d`;
  if (minutes % 60 === 0) return `${minutes / 60}h`;
  return `${Math.floor(minutes / 60)}h ${minutes % 60}min`;
}

export function pluralize(count: number, noun: string): string {
  return `${count} ${noun}${count === 1 ? "" : "s"}`;
}

export interface EvaluationSummary {
  tone: BadgeProps["variant"];
  title: string;
}

/** Headline for a simulation: did the rule run, and which way did it go. */
export function summarizeEvaluation(evaluation: Pick<Evaluation, "should_run" | "branch" | "actions">, channel: MessageChannel, channelMatched: boolean): EvaluationSummary {
  const count = evaluation.actions?.length ?? 0;
  if (evaluation.should_run && evaluation.branch === "then") return { tone: "default", title: `Matches. ${pluralize(count, "action")} would run.` };
  if (evaluation.should_run && evaluation.branch === "else") return { tone: "secondary", title: `Doesn’t match. ${pluralize(count, "otherwise action")} would run.` };
  if (!channelMatched) return { tone: "outline", title: `Not checked. This rule doesn’t run on ${channelLabels[channel]}.` };
  return { tone: "outline", title: "Doesn’t match. Nothing would happen." };
}
