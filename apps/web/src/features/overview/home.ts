import type { Channel } from "@/features/channels/api";
import { formatMinutes } from "@/shared/lib/format";
import type { AssistantStatus, AttentionItem, RuleSummary, StatusList, WorkspaceHealth } from "./api";

export interface ChannelProblem {
  channel: Channel;
  problems: string[];
}

/**
 * Channels that cannot currently receive or send, from the statuses stored by
 * the channel verification endpoints. Disabled channels are switched off on
 * purpose, so they are not reported as broken.
 */
export function channelProblems(channels: Channel[]): ChannelProblem[] {
  return channels
    .map((channel) => ({ channel, problems: problemsFor(channel) }))
    .filter((entry) => entry.problems.length > 0);
}

function problemsFor(channel: Channel): string[] {
  if (channel.status === "disabled") return [];
  const problems: string[] = [];
  if (channel.channel === "email") {
    if (channel.inbox_status === "needs_attention") problems.push("Inbox connection failed");
    else if (channel.status === "needs_attention") problems.push("Connection check failed");
    else if (channel.status === "unverified") problems.push("Inbox not verified yet");
    if (channel.outbox_status === "needs_attention") problems.push("Outbox connection failed");
    return problems;
  }
  if (channel.status === "needs_attention") problems.push("Connection check failed");
  if (channel.status === "unverified") problems.push("Not verified yet");
  return problems;
}

export interface SetupInputs {
  channels: Channel[];
  assistant: AssistantStatus;
  knowledge: StatusList;
  rules: RuleSummary[];
  automations: StatusList;
}

export interface SetupStep {
  id: string;
  label: string;
  detail: string;
  done: boolean;
  /** Path segments inside the workspace where the step is completed. */
  to: string[];
}

/** First-run steps, each derived from stored state rather than remembered clicks. */
export function setupSteps({ channels, assistant, knowledge, rules, automations }: SetupInputs): SetupStep[] {
  const canSend = channels.some(
    (channel) => (channel.channel === "email" && channel.outbox_status === "connected") || (channel.channel === "whatsapp" && channel.status === "active"),
  );
  return [
    {
      id: "channel",
      label: "Connect a channel",
      detail: "Connect email, WhatsApp, or a website API so customer messages arrive here.",
      done: channels.some((channel) => channel.status === "active"),
      to: ["settings", "channels"],
    },
    {
      id: "outbox",
      label: "Set up sending",
      detail: "Link an email outbox, verify a WhatsApp number, or configure a website API so your team can reply from Inquiry.",
      done: canSend || channels.some((channel) => channel.channel === "website" && channel.status === "active"),
      to: ["settings", "channels"],
    },
    {
      id: "assistant",
      label: "Configure the reply assistant",
      detail: "Choose reply behavior for email, WhatsApp, and website visitors, with a handoff message for safe automatic replies.",
      done: assistant.email_reply_mode !== "off" || assistant.whatsapp_reply_mode !== "off" || assistant.website_reply_mode !== "off",
      to: ["settings", "assistant"],
    },
    {
      id: "knowledge",
      label: "Publish knowledge",
      detail: "Published facts are what the assistant may rely on when drafting.",
      done: knowledge.items.some((item) => item.status === "published"),
      to: ["knowledge"],
    },
    {
      id: "escalation",
      label: "Create an escalation rule",
      detail: "Send messages with phrases like “refund” or “urgent” to a person automatically.",
      done: rules.some((rule) => rule.enabled),
      to: ["settings", "escalation-rules"],
    },
    {
      id: "automation",
      label: "Publish an automation",
      detail: "Automations run on new inbound messages and can assign, escalate or create a lead.",
      done: automations.items.some((item) => item.status === "active"),
      to: ["automations"],
    },
  ];
}

const MINUTE_MS = 60_000;

export interface SlaStatus {
  text: string;
  overdue: boolean;
}

/** SLA position of an active escalation, or null when it has no SLA. */
export function slaStatus(item: Pick<AttentionItem, "sla_due_at">, now: Date): SlaStatus | null {
  if (!item.sla_due_at) return null;
  const remaining = new Date(item.sla_due_at).getTime() - now.getTime();
  const minutes = formatMinutes(Math.max(1, Math.abs(remaining) / MINUTE_MS));
  return remaining <= 0 ? { text: `Overdue by ${minutes}`, overdue: true } : { text: `Due in ${minutes}`, overdue: false };
}

export function countOverdue(items: AttentionItem[], now: Date): number {
  return items.filter((item) => slaStatus(item, now)?.overdue).length;
}

export function attentionTitle(item: Pick<AttentionItem, "contact_name" | "contact_address" | "subject">): string {
  return item.contact_name || item.contact_address || item.subject || "Unknown contact";
}

/** One thing on Home that failed and needs a person, with where to fix it. */
export interface FixItem {
  key: string;
  title: string;
  detail: string;
  /** Path segments inside the workspace, passed to useWorkspacePath. */
  to: string[];
  action: string;
}

/**
 * Everything Home reports as broken, most consequential first: replies whose
 * delivery is uncertain (a customer may be waiting or may get a duplicate),
 * channels and mailboxes that cannot connect, failed automation runs, and
 * messages the assistant could not draft for.
 */
export function fixItems(channels: ChannelProblem[], health: WorkspaceHealth): FixItem[] {
  const items: FixItem[] = health.uncertain_replies.map((reply) => ({
    key: `reply-${reply.message_id}`,
    title: "Reply delivery is uncertain",
    detail: "Confirm with the customer whether it arrived, then record the outcome. It will not be resent automatically.",
    to: ["inbox", reply.conversation_id],
    action: "Review",
  }));
  for (const { channel, problems } of channels) {
    items.push({
      key: `channel-${channel.id}`,
      title: channel.name || channel.address,
      detail: problems.join(" · "),
      to: ["settings", "channels"],
      action: "Fix",
    });
  }
  for (const problem of health.mailbox_sync_problems) {
    items.push({
      key: `sync-${problem.account_id}`,
      title: `${problem.address} is not syncing`,
      detail: `${problem.consecutive_failures} failed ${problem.consecutive_failures === 1 ? "attempt" : "attempts"} in a row${problem.detail ? `: ${problem.detail}` : ""}`,
      to: ["settings", "channels"],
      action: "Fix",
    });
  }
  for (const run of health.failed_automation_runs) {
    items.push({
      key: `run-${run.run_id}`,
      title: `Automation "${run.workflow_name}" failed`,
      detail: run.error || "A run did not complete.",
      to: ["automations", run.workflow_id],
      action: "Review",
    });
  }
  if (health.drafts_not_generated > 0) {
    const count = health.drafts_not_generated;
    items.push({
      key: "drafts-not-generated",
      title: `${count} ${count === 1 ? "conversation has" : "conversations have"} no AI draft`,
      detail: "The assistant tried three times and stopped. Reply to these yourself, or check the assistant settings.",
      to: ["settings", "assistant"],
      action: "Check",
    });
  }
  return items;
}
