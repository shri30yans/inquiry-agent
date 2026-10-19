import { useCallback, useRef, useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { inWorkspace, request } from "@/shared/api/client";
import { channelKeys } from "@/shared/api/channels";
import { createEmailChannel, updateEmailChannel, verifyChannel } from "@/features/channels/api";
import { agentKeys, type Agent } from "@/features/agents/api";
import { handlingKeys, type HandlingPolicy } from "@/features/handling/api";
import { useWorkspace } from "@/features/session/workspace";
import { runAutoReplySetup, SETUP_STEPS, SetupStepError, type SetupApi, type SetupProgress, type SetupRequest, type SetupStepId, type StepState } from "./setup";

export type SetupStatus = "idle" | "running" | "failed" | "done";
export type StepStates = Record<SetupStepId, StepState>;

const initialSteps = (): StepStates => Object.fromEntries(SETUP_STEPS.map((step) => [step.id, "pending"])) as StepStates;

function realApi(workspaceId: string): SetupApi {
  const query = inWorkspace(workspaceId);
  return {
    linkEmail: (direction, channelId, input) => (channelId ? updateEmailChannel(workspaceId, channelId, direction, input) : createEmailChannel(workspaceId, direction, input)),
    verify: (channelId, direction) => verifyChannel(workspaceId, channelId, direction),
    createAgent: (input) => request<Agent>("/agents", { method: "POST", query, body: input }),
    publishAgent: (agentId, revision) => request(`/agents/${agentId}/publish`, { method: "POST", query, body: { expected_revision: revision } }),
    createPolicy: (input) => request<HandlingPolicy>("/handling-policies", { method: "POST", query, body: input }),
    assignPolicy: (channelId, policyId) => request(`/channels/${channelId}/handling-policy`, { method: "PUT", query, body: { policy_id: policyId } }),
  };
}

/**
 * Drives the one-page setup. Results are kept between attempts, so pressing
 * the button again after a failure resumes at the step that failed rather than
 * creating a second mailbox, Agent or policy.
 */
export function useAutoReplySetup() {
  const { id: workspaceId } = useWorkspace();
  const client = useQueryClient();
  const progress = useRef<SetupProgress>({});
  const [steps, setSteps] = useState<StepStates>(initialSteps);
  const [status, setStatus] = useState<SetupStatus>("idle");
  const [failure, setFailure] = useState<{ step: SetupStepId; message: string }>();

  const start = useCallback(async (input: SetupRequest) => {
    setStatus("running");
    setFailure(undefined);
    try {
      await runAutoReplySetup(realApi(workspaceId), input, progress.current, (step, state) => {
        setSteps((current) => ({ ...current, [step]: state }));
      });
      setStatus("done");
    } catch (error) {
      setStatus("failed");
      setFailure(error instanceof SetupStepError ? { step: error.step, message: error.message } : { step: "inbox", message: error instanceof Error ? error.message : "An unexpected error occurred. Try again." });
    } finally {
      await Promise.all([
        client.invalidateQueries({ queryKey: channelKeys.all(workspaceId) }),
        client.invalidateQueries({ queryKey: agentKeys.list(workspaceId) }),
        client.invalidateQueries({ queryKey: handlingKeys.list(workspaceId) }),
        client.invalidateQueries({ queryKey: ["home", workspaceId] }),
      ]);
    }
  }, [client, workspaceId]);

  return { steps, status, failure, start };
}
