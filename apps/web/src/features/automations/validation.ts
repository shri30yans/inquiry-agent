import { LIMITS, type Action, type Condition } from "./definition";
import type { AutomationDraft } from "./draftReducer";
import { z } from "zod";

export const automationDetailsSchema = z.object({
  name: z.string().trim().min(1, "Give the automation a name.").max(LIMITS.name, `Use ${LIMITS.name} characters or fewer.`),
  description: z.string().max(LIMITS.description, `Use ${LIMITS.description} characters or fewer.`),
});
export type AutomationDetails = z.infer<typeof automationDetailsSchema>;

/**
 * Problems the server would reject, keyed to the control that can fix them.
 * Mirrors NormalizeAndValidate in internal/workflows/definition.go and the
 * name/description checks in internal/httpapi/workflows.go.
 */
export interface DraftIssues {
  name?: string;
  description?: string;
  channels?: string;
  /** Keyed by condition key. */
  conditions: Record<string, string>;
  /** Keyed by action key; at most one message per action. */
  actions: Record<string, string>;
}

/**
 * @param memberIds active workspace members, when known; teammates outside
 * this set would make publishing fail.
 */
export function validateDraft(draft: AutomationDraft, memberIds?: ReadonlySet<string>): DraftIssues {
  const { definition } = draft;
  const issues: DraftIssues = { conditions: {}, actions: {} };
  const details = automationDetailsSchema.safeParse(draft);
  if (!details.success) {
    for (const issue of details.error.issues) {
      if (issue.path[0] === "name") issues.name = issue.message;
      if (issue.path[0] === "description") issues.description = issue.message;
    }
  }
  if (definition.trigger.channels.length === 0) issues.channels = "Choose at least one channel.";

  for (const condition of definition.conditions) {
    const message = conditionIssue(condition);
    if (message) issues.conditions[condition.key] = message;
  }
  for (const branch of [definition.actions, definition.else_actions]) {
    let escalations = 0;
    for (const action of branch) {
      if (action.type === "escalate_conversation") escalations += 1;
      const message = escalations > 1 && action.type === "escalate_conversation" ? "A branch can escalate only once." : actionIssue(action, memberIds);
      if (message) issues.actions[action.key] = message;
    }
  }
  return issues;
}

export function hasIssues(issues: DraftIssues): boolean {
  return Boolean(issues.name ?? issues.description ?? issues.channels) || Object.keys(issues.conditions).length > 0 || Object.keys(issues.actions).length > 0;
}

export function issueCount(issues: DraftIssues): number {
  const top = [issues.name, issues.description, issues.channels].filter(Boolean).length;
  return top + Object.keys(issues.conditions).length + Object.keys(issues.actions).length;
}

function conditionIssue(condition: Condition): string | undefined {
  const value = condition.value.trim();
  if (!value) return "Enter the text to match.";
  if (Array.from(value).length > LIMITS.conditionValue) return `Use ${LIMITS.conditionValue} characters or fewer.`;
  return undefined;
}

function actionIssue(action: Action, memberIds?: ReadonlySet<string>): string | undefined {
  const userId = action.user_id?.trim() ?? "";
  if (userId && memberIds && !memberIds.has(userId)) return "The chosen teammate is no longer an active member.";
  switch (action.type) {
    case "assign_conversation":
      return userId ? undefined : "Choose who to assign the conversation to.";
    case "escalate_conversation": {
      const reason = action.reason.trim();
      if (!reason) return "Give a reason for the escalation.";
      if (reason.length > LIMITS.reason) return `Keep the reason to ${LIMITS.reason} characters or fewer.`;
      const sla = action.sla_minutes ?? 0;
      if (!Number.isInteger(sla) || sla < 0 || sla > LIMITS.slaMinutes) return `The response target must be between 0 and ${LIMITS.slaMinutes} minutes.`;
      return undefined;
    }
    case "create_lead": {
      const title = action.title.trim();
      if (!title) return "Give the lead a title.";
      if (title.length > LIMITS.leadTitle) return `Keep the title to ${LIMITS.leadTitle} characters or fewer.`;
      return undefined;
    }
  }
}
