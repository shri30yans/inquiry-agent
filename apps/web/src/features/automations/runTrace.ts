import type { ActionTrace, RunTrace, WorkflowRun } from "./api";
import type { Action } from "./definition";

/** A trace whose rule was evaluated, so its branch is known. */
export type EvaluatedTrace = RunTrace & { branch: NonNullable<RunTrace["branch"]> };

/** The run's evaluation, or null when it failed before the rule was evaluated. */
export function readTrace(run: Pick<WorkflowRun, "trace">): EvaluatedTrace | null {
  const { trace } = run;
  return typeof trace.branch === "string" ? { ...trace, branch: trace.branch } : null;
}

/** Finds the configured action a trace entry refers to, from the definition the run used. */
export function findAction(run: Pick<WorkflowRun, "definition">, key: string): Action | undefined {
  const { actions, else_actions: elseActions = [] } = run.definition;
  return [...actions, ...elseActions].find((action) => action.key === key);
}

/** What happened to one action, beyond its status, when there is something worth saying. */
export function actionOutcome(trace: ActionTrace): string | undefined {
  if (trace.status === "failed") return trace.error ?? "The action failed.";
  if (trace.status === "rolled_back") return "Undone because a later action in this run failed.";
  if (trace.type === "assign_conversation" && trace.output?.changed === false) return "Already assigned to this teammate; nothing changed.";
  if (trace.type === "create_lead" && trace.output?.created === false) return "The conversation already had an open lead, so no new lead was created.";
  return undefined;
}

export function branchSummary(trace: EvaluatedTrace, run: Pick<WorkflowRun, "definition" | "input">): string {
  const watched: readonly string[] = run.definition.trigger.channels;
  if (trace.branch === "none" && !watched.includes(run.input.channel)) return "The message arrived on a channel this rule does not watch, so nothing ran.";
  switch (trace.branch) {
    case "then":
      return "The message matched, so the rule’s actions ran.";
    case "else":
      return "The message did not match, so the otherwise actions ran.";
    case "none":
      return "The message did not match and there were no otherwise actions, so nothing ran.";
  }
}
