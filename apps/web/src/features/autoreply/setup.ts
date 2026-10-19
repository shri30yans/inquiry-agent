import type { Agent } from "@/features/agents/api";
import type { HandlingPolicy, HandlingPolicyInput } from "@/features/handling/api";
import type { ChannelSaved, EmailChannelInput, EmailDirection } from "@/features/channels/api";
import type { StarterAgent } from "./starter";
import { POLICY_NAME } from "./starter";

export type SetupStepId = "inbox" | "outbox" | "agent" | "policy";
export type StepState = "pending" | "running" | "done" | "failed";

export const SETUP_STEPS: ReadonlyArray<{ id: SetupStepId; title: string; detail: string }> = [
  { id: "inbox", title: "Connect the inbox", detail: "Checking that Inquiry can read new email." },
  { id: "outbox", title: "Connect the outbox", detail: "Checking that Inquiry can send replies as you." },
  { id: "agent", title: "Create and publish the Agent", detail: "Saving the instructions and making them live." },
  { id: "policy", title: "Turn on automatic replies", detail: "Sending safe replies without waiting for a person." },
];

/** The API calls the flow needs; the page supplies the real ones, tests supply fakes. */
export interface SetupApi {
  linkEmail(direction: EmailDirection, channelId: string | undefined, input: EmailChannelInput): Promise<ChannelSaved>;
  verify(channelId: string, direction: EmailDirection): Promise<unknown>;
  createAgent(input: Pick<Agent, "name" | "instructions" | "safety_rules">): Promise<Agent>;
  publishAgent(agentId: string, revision: number): Promise<unknown>;
  createPolicy(input: HandlingPolicyInput): Promise<HandlingPolicy>;
  assignPolicy(channelId: string, policyId: string): Promise<unknown>;
}

/**
 * What has been created so far. Setup is resumable: a retry skips steps whose
 * results are recorded here instead of creating duplicates.
 */
export interface SetupProgress {
  channelId?: string;
  inboxVerified?: boolean;
  outboxVerified?: boolean;
  agentId?: string;
  agentRevision?: number;
  agentPublished?: boolean;
  policyId?: string;
  policyAssigned?: boolean;
}

export class SetupStepError extends Error {
  readonly step: SetupStepId;
  constructor(step: SetupStepId, cause: unknown) {
    super(cause instanceof Error ? cause.message : "An unexpected error occurred. Try again.", { cause });
    this.name = "SetupStepError";
    this.step = step;
  }
}

export interface SetupRequest {
  email: (direction: EmailDirection) => EmailChannelInput;
  agent: StarterAgent;
}

/**
 * Runs the setup in order, recording results in `progress` as each lands so a
 * failure leaves everything already created in place. Throws SetupStepError
 * naming the step that failed.
 */
export async function runAutoReplySetup(
  api: SetupApi,
  request: SetupRequest,
  progress: SetupProgress,
  onStep: (step: SetupStepId, state: StepState) => void,
): Promise<void> {
  const run = async (step: SetupStepId, skip: boolean, work: () => Promise<void>) => {
    if (skip) {
      onStep(step, "done");
      return;
    }
    onStep(step, "running");
    try {
      await work();
    } catch (error) {
      onStep(step, "failed");
      throw new SetupStepError(step, error);
    }
    onStep(step, "done");
  };

  await run("inbox", Boolean(progress.inboxVerified), async () => {
    const saved = await api.linkEmail("inbox", progress.channelId, request.email("inbox"));
    progress.channelId = saved.id;
    await api.verify(saved.id, "inbox");
    progress.inboxVerified = true;
  });
  await run("outbox", Boolean(progress.outboxVerified), async () => {
    const channelId = requireValue(progress.channelId, "channel");
    await api.linkEmail("outbox", channelId, request.email("outbox"));
    await api.verify(channelId, "outbox");
    progress.outboxVerified = true;
  });
  await run("agent", Boolean(progress.agentPublished), async () => {
    if (!progress.agentId) {
      const { name, instructions, safety_rules } = request.agent;
      const agent = await api.createAgent({ name, instructions, safety_rules });
      progress.agentId = agent.id;
      progress.agentRevision = agent.revision;
    }
    await api.publishAgent(progress.agentId, progress.agentRevision ?? 1);
    progress.agentPublished = true;
  });
  await run("policy", Boolean(progress.policyAssigned), async () => {
    if (!progress.policyId) {
      const policy = await api.createPolicy({
        name: POLICY_NAME,
        response_mode: "safe_auto",
        handoff_message: request.agent.handoff_message,
        agent_id: requireValue(progress.agentId, "agent"),
        known_answers: [],
        escalation_rule_ids: [],
      });
      progress.policyId = policy.id;
    }
    await api.assignPolicy(requireValue(progress.channelId, "channel"), progress.policyId);
    progress.policyAssigned = true;
  });
}

function requireValue<T>(value: T | undefined, name: string): T {
  if (value === undefined) throw new Error(`Setup cannot continue: the ${name} was not created.`);
  return value;
}
