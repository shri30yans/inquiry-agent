import type { BadgeProps } from "@/shared/ui/badge";
import type { Channel } from "@/shared/api/channelTypes";
import type { ChannelStatus, DirectionStatus, EmailDirection } from "./api";

export interface StatusLabel {
  label: string;
  tone: BadgeProps["variant"];
}

const directionLabels: Record<DirectionStatus, StatusLabel> = {
  connected: { label: "Linked", tone: "default" },
  not_connected: { label: "Not linked", tone: "secondary" },
  needs_attention: { label: "Needs attention", tone: "destructive" },
};

const accountLabels: Record<ChannelStatus, StatusLabel> = {
  active: { label: "Connected", tone: "default" },
  unverified: { label: "Not verified", tone: "secondary" },
  needs_attention: { label: "Needs attention", tone: "destructive" },
  disabled: { label: "Disabled", tone: "outline" },
};

export function directionStatusLabel(status: DirectionStatus): StatusLabel {
  return directionLabels[status];
}

export function accountStatusLabel(status: ChannelStatus): StatusLabel {
  return accountLabels[status];
}

export function directionStatus(channel: Channel, direction: EmailDirection): DirectionStatus {
  return direction === "inbox" ? channel.inbox_status : channel.outbox_status;
}

/** The server only syncs email accounts whose inbox has been verified. */
export function canSync(channel: Channel): boolean {
  return channel.channel === "email" && channel.status === "active";
}

export function channelTitle(channel: Pick<Channel, "name" | "address">): string {
  return channel.name.trim() || channel.address;
}

/** Whether a direction has saved server settings, and so may keep its saved password. */
export function hasSavedSetup(channel: Channel | undefined, direction: EmailDirection): boolean {
  return Boolean(channel?.email_setup?.[direction].server);
}
