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
