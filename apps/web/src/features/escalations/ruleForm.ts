import { formatMinutes } from "@/shared/lib/format";
import { z } from "zod";
import type { NewEscalationRule } from "./api";

/** Limits enforced by createEscalationRule in internal/httpapi/escalation.go. */
export const RULE_LIMITS = {
  name: 120,
  matchText: 200,
  priorityMax: 1000,
  slaMinutesMax: 10_080,
} as const;

/** The form as typed: number inputs stay strings until validated. */
export interface RuleDraft {
  name: string;
  matchText: string;
  assigneeUserId: string;
  priority: string;
  slaMinutes: string;
}

export const emptyRuleDraft: RuleDraft = { name: "", matchText: "", assigneeUserId: "", priority: "100", slaMinutes: "0" };

export type RuleErrors = Partial<Record<keyof RuleDraft, string>>;

export type RuleValidation = { ok: true; rule: NewEscalationRule } | { ok: false; errors: RuleErrors };

export function validateRule(draft: RuleDraft): RuleValidation {
  const errors: RuleErrors = {};
  const name = draft.name.trim();
  const matchText = draft.matchText.trim();
  const priority = parseWhole(draft.priority);
  const slaMinutes = parseWhole(draft.slaMinutes);

  if (!name) errors.name = "Name the rule.";
  else if (name.length > RULE_LIMITS.name) errors.name = `Use at most ${RULE_LIMITS.name} characters.`;
  if (!matchText) errors.matchText = "Enter the phrase to look for.";
  else if (matchText.length > RULE_LIMITS.matchText) errors.matchText = `Use at most ${RULE_LIMITS.matchText} characters.`;
  if (priority === null || priority > RULE_LIMITS.priorityMax) errors.priority = `Enter a whole number from 0 to ${RULE_LIMITS.priorityMax}.`;
  if (slaMinutes === null || slaMinutes > RULE_LIMITS.slaMinutesMax) {
    errors.slaMinutes = `Enter whole minutes from 0 to ${RULE_LIMITS.slaMinutesMax} (7 days).`;
  }

  if (priority === null || slaMinutes === null || Object.keys(errors).length > 0) return { ok: false, errors };
  return {
    ok: true,
    rule: { name, match_text: matchText, assignee_user_id: draft.assigneeUserId, priority, sla_minutes: slaMinutes },
  };
}

export const ruleDraftSchema = z.object({ name: z.string(), matchText: z.string(), assigneeUserId: z.string(), priority: z.string(), slaMinutes: z.string() }).superRefine((draft, context) => {
  const result = validateRule(draft);
  if (result.ok) return;
  for (const [field, message] of Object.entries(result.errors)) if (message) context.addIssue({ code: "custom", path: [field], message });
});

/** A non-negative integer, or null for anything else (blank, decimals, negatives, text). */
function parseWhole(value: string): number | null {
  const trimmed = value.trim();
  if (!/^\d+$/.test(trimmed)) return null;
  return Number(trimmed);
}

/** "No SLA" for zero, otherwise a compact duration such as "45m" or "2.0h". */
export function slaSummary(minutes: number): string {
  return minutes > 0 ? `SLA ${formatMinutes(minutes)}` : "No SLA";
}
