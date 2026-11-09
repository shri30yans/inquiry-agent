import { useMutation } from "@tanstack/react-query";
import { inWorkspace, request } from "@/shared/api/client";
import { useWorkspace } from "@/features/session/workspace";

/** Which saved form of the agent to test: the working draft or the published version. */
export type TestVersion = "draft" | "live";
export type SegmentKind = "courtesy" | "fact" | "question";
/** What the agent would do: send, hold for a person, hand off, or leave a draft. */
export type Decision = "send" | "hold" | "handoff" | "draft";
export type CheckState = "pass" | "fail" | "skipped";

export interface TestTurn {
  role: "user" | "assistant";
  content: string;
}

export interface TestScenario {
  channel: "website" | "email" | "whatsapp";
  subject: string;
  message: string;
  earlier: TestTurn[];
  version: TestVersion;
}

export interface TestSegment {
  kind: SegmentKind;
  text: string;
  entry_id: string;
  quote: string;
  /** Checks this segment failed, in words. */
  issues: string[];
}

export interface TestSource {
  id: string;
  title: string;
  version: number;
  body: string;
  /** True when a fact in the reply relies on this entry. */
  cited: boolean;
}

export interface TestCheck {
  id: string;
  label: string;
  state: CheckState;
  detail: string;
}

export interface ToolStep {
  call_id: string;
  name: string;
  state: "requested" | "executed" | "confirmed" | "failed" | "unknown";
  detail?: string;
}

export interface TestResult {
  decision: Decision;
  reason: string;
  intent: string;
  /** What the customer would read: the reply, or the fixed handoff message. */
  reply: string;
  segments: TestSegment[];
  sources: TestSource[];
  checks: TestCheck[];
  hold: { code: string; detail: string } | null;
  tool_evidence: ToolStep[];
  rationale: string;
  unanswered_questions: string[];
  elapsed_ms: number;
  version: TestVersion;
}

/** Runs one scenario through the same pipeline live replies use. Nothing is saved or sent. */
export function useRunAgentTest() {
  const { id } = useWorkspace();
  return useMutation({
    mutationFn: ({ agentId, scenario }: { agentId: string; scenario: TestScenario }) =>
      request<TestResult>(`/agents/${agentId}/test`, { method: "POST", query: inWorkspace(id), body: scenario }),
  });
}
