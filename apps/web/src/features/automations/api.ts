import { keepPreviousData, useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { inWorkspace, request } from "@/shared/api/client";
import { useWorkspace } from "@/features/session/workspace";
import type { Action, Branch, Condition, Definition, DraftDefinition, MessageChannel } from "./definition";

/** Archived automations are never listed, so the list only carries these states. */
export type WorkflowStatus = "draft" | "active" | "paused";

export interface WorkflowSummary {
  id: string;
  name: string;
  description: string;
  status: WorkflowStatus;
  /** The newest version, which is the editable draft when one exists. */
  version_id: string;
  version: number;
  definition: Definition;
  updated_at: string;
}

export interface WorkflowList {
  items: WorkflowSummary[];
  can_manage: boolean;
  has_more: boolean;
}

export interface WorkflowSave {
  name: string;
  description: string;
  definition: DraftDefinition;
}

export interface GenerateRequest {
  goal: string;
  channels: MessageChannel[];
}

/** An editable, server-validated draft. Generation never saves or publishes anything. */
export interface GeneratedWorkflow {
  name: string;
  description: string;
  definition: Definition;
  /** Requirements from the goal that the automation engine cannot fulfil. */
  limitations: string[];
}

export interface MessageInput {
  channel: string;
  subject: string;
  body: string;
}

export interface ConditionResult extends Condition {
  /** The text the condition was compared against, truncated to 500 characters. */
  actual: string;
  passed: boolean;
}

export interface Evaluation {
  matched: boolean;
  should_run: boolean;
  branch: Branch | "none";
  conditions: ConditionResult[];
  actions: Action[] | null;
}

export type RunMode = "test" | "live" | "retry";
export type RunStatus = "skipped" | "completed" | "failed" | "running";
export type ActionTraceStatus = "succeeded" | "failed" | "rolled_back";

export interface ActionOutput {
  assignee_user_id?: string;
  changed?: boolean;
  escalation_id?: string;
  reason?: string;
  sla_minutes?: number;
  lead_id?: string;
  created?: boolean;
}

export interface ActionTrace {
  key: string;
  type: Action["type"];
  status: ActionTraceStatus;
  output?: ActionOutput;
  error?: string;
}

/**
 * What a run decided and did. Always a JSON object; it is empty ({}) when the
 * run failed before its rule could be evaluated, so every field is optional.
 */
export interface RunTrace {
  branch?: Branch | "none";
  conditions?: ConditionResult[];
  actions?: ActionTrace[];
  transaction_rolled_back?: boolean;
}

export interface WorkflowRun {
  id: string;
  version_id: string;
  mode: RunMode;
  status: RunStatus;
  source_message_id: string | null;
  conversation_id: string | null;
  definition: Definition;
  input: MessageInput;
  trace: RunTrace;
  error: string | null;
  started_at: string;
  finished_at: string;
  retry_of_run_id: string | null;
  /** Name of the person who started this retry; empty for automatic runs. */
  retried_by: string;
  /** The server permits one retry per failed or stalled live attempt. */
  can_retry: boolean;
}

export interface RetryResult {
  id: string;
  status: "completed" | "failed";
  error?: string;
}

export const workflowKeys = {
  all: (workspaceId: string) => ["workflows", workspaceId] as const,
  runs: (workspaceId: string, workflowId: string) => ["workflows", workspaceId, "runs", workflowId] as const,
};

/**
 * Stands in for the id of an automation that has not been saved. The server
 * accepts it when simulating, and the page uses it as the "create" route segment.
 */
export const NEW_WORKFLOW_ID = "new";

const path = (...segments: string[]) => `/workflows/${segments.map(encodeURIComponent).join("/")}`;

const WORKFLOW_PAGE_SIZE = 100;

export function listWorkflows(workspaceId: string, offset = 0): Promise<WorkflowList> {
  return request<WorkflowList>("/workflows", { query: inWorkspace(workspaceId, { limit: WORKFLOW_PAGE_SIZE, offset }) });
}

export function createWorkflow(workspaceId: string, body: WorkflowSave): Promise<{ id: string }> {
  return request("/workflows", { method: "POST", query: inWorkspace(workspaceId), body });
}

export async function updateWorkflow(workspaceId: string, id: string, body: WorkflowSave): Promise<void> {
  await request(path(id), { method: "PUT", query: inWorkspace(workspaceId), body });
}

export async function publishWorkflow(workspaceId: string, id: string): Promise<void> {
  await request(path(id, "publish"), { method: "POST", query: inWorkspace(workspaceId) });
}

export async function pauseWorkflow(workspaceId: string, id: string): Promise<void> {
  await request(path(id, "pause"), { method: "POST", query: inWorkspace(workspaceId) });
}

export async function resumeWorkflow(workspaceId: string, id: string): Promise<void> {
  await request(path(id, "resume"), { method: "POST", query: inWorkspace(workspaceId) });
}

export function generateWorkflow(workspaceId: string, body: GenerateRequest): Promise<GeneratedWorkflow> {
  return request<GeneratedWorkflow>("/workflows/generate", { method: "POST", query: inWorkspace(workspaceId), body });
}

/** Evaluates a definition against a sample message. Use NEW_WORKFLOW_ID for an automation that is not saved yet. */
export function simulateWorkflow(workspaceId: string, id: string, definition: DraftDefinition, input: MessageInput): Promise<Evaluation> {
  return request<Evaluation>(path(id, "simulate"), { method: "POST", query: inWorkspace(workspaceId), body: { definition, input } });
}

export function listWorkflowRuns(workspaceId: string, id: string): Promise<{ items: WorkflowRun[] }> {
  return request(path(id, "runs"), { query: inWorkspace(workspaceId) });
}

export function retryWorkflowRun(workspaceId: string, id: string, runId: string): Promise<RetryResult> {
  return request<RetryResult>(path(id, "runs", runId, "retry"), { method: "POST", query: inWorkspace(workspaceId) });
}

export function useWorkflows() {
  const { id } = useWorkspace();
  const result = useInfiniteQuery({
    queryKey: workflowKeys.all(id),
    initialPageParam: 0,
    queryFn: ({ pageParam }) => listWorkflows(id, pageParam),
    getNextPageParam: (lastPage, pages) => lastPage.has_more ? pages.length * WORKFLOW_PAGE_SIZE : undefined,
    placeholderData: keepPreviousData,
  });
  const pages = result.data?.pages;
  return {
    ...result,
    data: pages ? {
      items: pages.flatMap((page) => page.items),
      can_manage: pages[0]?.can_manage ?? false,
      has_more: pages.at(-1)?.has_more ?? false,
    } : undefined,
  };
}

export function useWorkflowRuns(workflowId: string) {
  const { id } = useWorkspace();
  return useQuery({ queryKey: workflowKeys.runs(id, workflowId), queryFn: () => listWorkflowRuns(id, workflowId) });
}

/** Saving, publishing, pausing and resuming all refresh the automation list. */
export function useWorkflowMutations() {
  const { id } = useWorkspace();
  const client = useQueryClient();
  const onSuccess = async () => { await Promise.all([client.invalidateQueries({ queryKey: workflowKeys.all(id) }), client.invalidateQueries({ queryKey: ["home", id] })]); };
  return {
    create: useMutation({ mutationFn: (body: WorkflowSave) => createWorkflow(id, body), onSuccess }),
    update: useMutation({ mutationFn: ({ workflowId, body }: { workflowId: string; body: WorkflowSave }) => updateWorkflow(id, workflowId, body), onSuccess }),
    publish: useMutation({ mutationFn: (workflowId: string) => publishWorkflow(id, workflowId), onSuccess }),
    pause: useMutation({ mutationFn: (workflowId: string) => pauseWorkflow(id, workflowId), onSuccess }),
    resume: useMutation({ mutationFn: (workflowId: string) => resumeWorkflow(id, workflowId), onSuccess }),
  };
}

export function useGenerateWorkflow() {
  const { id } = useWorkspace();
  return useMutation({ mutationFn: (body: GenerateRequest) => generateWorkflow(id, body) });
}

export function useSimulateWorkflow(workflowId: string) {
  const { id } = useWorkspace();
  return useMutation({ mutationFn: ({ definition, input }: { definition: DraftDefinition; input: MessageInput }) => simulateWorkflow(id, workflowId, definition, input) });
}

export function useRetryWorkflowRun(workflowId: string) {
  const { id } = useWorkspace();
  const client = useQueryClient();
  return useMutation({
    mutationFn: (runId: string) => retryWorkflowRun(id, workflowId, runId),
    onSuccess: () => client.invalidateQueries({ queryKey: workflowKeys.runs(id, workflowId) }),
  });
}

export function useWorkflow(workflowId: string | undefined) {
  const { id } = useWorkspace();
  return useQuery({ queryKey: ["workflows", id, "detail", workflowId], enabled: !!workflowId && workflowId !== NEW_WORKFLOW_ID, queryFn: () => request<{ item: WorkflowSummary; can_manage: boolean }>(path(workflowId ?? ""), { query: inWorkspace(id) }) });
}
