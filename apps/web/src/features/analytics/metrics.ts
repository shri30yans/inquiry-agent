import { formatMinutes } from "@/shared/lib/format";

export interface ChannelShare {
  channel: string;
  label: string;
  count: number;
  /** Share of all inbound messages in the period, 0–100. */
  percent: number;
}

/** Inbound messages per channel, largest first, with each channel's share of the total. */
export function channelShares(byChannel: Record<string, number>): ChannelShare[] {
  const entries = Object.entries(byChannel).filter(([, count]) => count > 0);
  const total = entries.reduce((sum, [, count]) => sum + count, 0);
  return entries
    .map(([channel, count]) => ({ channel, label: channelName(channel), count, percent: total ? (count / total) * 100 : 0 }))
    .sort((a, b) => b.count - a.count || a.label.localeCompare(b.label));
}

function channelName(channel: string): string {
  if (channel === "email") return "Email";
  if (channel === "whatsapp") return "WhatsApp";
  if (channel === "website") return "Website";
  return channel;
}

/** The API reports resolution in hours; show it on the same scale as response times. */
export function formatHours(hours: number | null): string {
  return hours === null ? "—" : formatMinutes(hours * 60);
}

export type HandlingKey = "known_answer" | "agent" | "teammate" | "handed_off" | "no_reply";

export interface HandlingShare {
  key: HandlingKey;
  label: string;
  count: number;
  /** Share of all conversations first received in the period, 0–100. */
  percent: number;
}

const handlingLabels: Record<HandlingKey, string> = {
  known_answer: "Known answer",
  agent: "AI agent",
  teammate: "Teammate",
  handed_off: "Handed off",
  no_reply: "No reply yet",
};

/** Who handled each conversation, in the order a message meets them. Empty when nothing was received. */
export function handlingShares(handledBy: Record<HandlingKey, number>): HandlingShare[] {
  const keys = Object.keys(handlingLabels) as HandlingKey[];
  const total = keys.reduce((sum, key) => sum + handledBy[key], 0);
  if (total === 0) return [];
  return keys.map((key) => ({ key, label: handlingLabels[key], count: handledBy[key], percent: (handledBy[key] / total) * 100 }));
}

/** Share of conversations answered by a known answer or the AI agent, with no person involved. */
export function automationRate(shares: HandlingShare[]): number | null {
  if (shares.length === 0) return null;
  return shares.filter((share) => share.key === "known_answer" || share.key === "agent").reduce((sum, share) => sum + share.percent, 0);
}
