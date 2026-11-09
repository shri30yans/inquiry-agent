import type { CheckState, Decision, TestSegment, TestSource, ToolStep } from "./api";

export type Tone = "success" | "warning" | "info";

export interface DecisionView {
  label: string;
  tone: Tone;
  /** What the customer-facing text is called in this outcome. */
  replyTitle: string;
}

/**
 * How each decision is worded. When the agent's own policy never sends on its
 * own, a reply that passed every check is described as a draft, not as sent.
 */
export function decisionView(decision: Decision, policySendsAutomatically: boolean): DecisionView {
  switch (decision) {
    case "send":
      return policySendsAutomatically
        ? { label: "Would be sent automatically", tone: "success", replyTitle: "What the customer would receive" }
        : { label: "Passed every check, but this policy keeps drafts for your team", tone: "info", replyTitle: "Draft for your team" };
    case "handoff":
      return { label: "Handed to your team", tone: "info", replyTitle: "What the customer would receive" };
    case "draft":
      return { label: "Left as a draft for your team", tone: "info", replyTitle: "Draft for your team" };
    case "hold":
      return { label: "Held for review", tone: "warning", replyTitle: "Proposed reply (not sent)" };
  }
}

const TOOL_LABELS: Record<string, string> = {
  knowledge_search: "Searched approved knowledge",
  contact_lookup: "Looked up the customer's contact",
  update_contact_field: "Updated a contact field (simulated)",
  request_contact_fields: "Asked the customer for details (simulated)",
  create_or_update_lead: "Created or updated a lead (simulated)",
  handoff_to_human: "Handed the conversation to a person",
};

export function toolLabel(name: string): string {
  return TOOL_LABELS[name] ?? name.replaceAll("_", " ");
}

export interface ToolRun {
  callId: string;
  name: string;
  state: ToolStep["state"];
  detail: string;
}

/** The loop records a step per state change; a person wants one line per call with its final state. */
export function toolRuns(steps: ToolStep[]): ToolRun[] {
  const order: string[] = [];
  const latest = new Map<string, ToolRun>();
  for (const step of steps) {
    if (!latest.has(step.call_id)) order.push(step.call_id);
    latest.set(step.call_id, { callId: step.call_id, name: step.name, state: step.state, detail: step.detail ?? "" });
  }
  return order.map((id) => latest.get(id) as ToolRun);
}

export const checkStateLabel: Record<CheckState, string> = { pass: "Passed", fail: "Failed", skipped: "Not needed" };

/** Numbers each cited entry in order of first use, so citations in the reply and the source list agree. */
export function citationNumbers(segments: TestSegment[]): Map<string, number> {
  const numbers = new Map<string, number>();
  for (const segment of segments) {
    if (segment.kind === "fact" && segment.entry_id && !numbers.has(segment.entry_id)) numbers.set(segment.entry_id, numbers.size + 1);
  }
  return numbers;
}

/** Cited sources first, in citation order, then the entries that were retrieved but not used. */
export function orderSources(sources: TestSource[], numbers: Map<string, number>): TestSource[] {
  const rank = (source: TestSource) => numbers.get(source.id) ?? Number.MAX_SAFE_INTEGER;
  return [...sources].sort((a, b) => rank(a) - rank(b));
}

export interface QuoteParts {
  before: string;
  quoted: string;
  after: string;
}

/** Splits an entry's text around the quote the agent used, ignoring case and spacing. Null when it is not found. */
export function splitAroundQuote(body: string, quote: string): QuoteParts | null {
  const needle = quote.trim();
  if (!needle) return null;
  const start = body.toLowerCase().indexOf(needle.toLowerCase());
  if (start < 0) return null;
  return { before: body.slice(0, start), quoted: body.slice(start, start + needle.length), after: body.slice(start + needle.length) };
}

export function formatElapsed(milliseconds: number): string {
  return milliseconds < 1000 ? `${milliseconds} ms` : `${(milliseconds / 1000).toFixed(1)} s`;
}
