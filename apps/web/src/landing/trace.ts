import type { Resolution } from "./handling";

export type StepState = "passed" | "owner" | "skipped";

export interface TraceStep {
  id: string;
  title: string;
  detail: string;
  state: StepState;
}

interface Stage {
  id: string;
  title: string;
  /** Checked, did not own the message. */
  passed: string;
  /** Never reached because an earlier stage owned the message. */
  skipped: string;
  owned: (resolution: Resolution) => string;
}

/** The product's evaluation order. Each message stops at the first stage that can safely own it. */
const stages: readonly Stage[] = [
  { id: "rules", title: "Rules for people-only topics", passed: "No escalation or approval rule applies.", skipped: "", owned: (resolution) => resolution.reason },
  { id: "known", title: "Known answers", passed: "No approved known answer matches.", skipped: "Not needed.", owned: () => "An approved answer matched. It is sent word for word, with no AI." },
  { id: "agent", title: "Agent, from published knowledge", passed: "Nothing published covers this, so the Agent does not guess.", skipped: "Not needed.", owned: () => "Replies only from published knowledge and cites it." },
];

export const STAGE_COUNT = stages.length;

function ownerIndex(method: string): number {
  if (method === "Escalation rule" || method === "Approval rule") return 0;
  if (method === "Known answer") return 1;
  if (method.startsWith("Agent")) return 2;
  return stages.length;
}

/** What each stage did for one message. Derived from the resolution, so the trace can never disagree with the outcome. */
export function traceFor(resolution: Resolution): TraceStep[] {
  const owner = ownerIndex(resolution.method);
  return stages.map((stage, index) => {
    if (index < owner) return { id: stage.id, title: stage.title, detail: stage.passed, state: "passed" };
    if (index === owner) return { id: stage.id, title: stage.title, detail: stage.owned(resolution), state: "owner" };
    return { id: stage.id, title: stage.title, detail: stage.skipped, state: "skipped" };
  });
}
