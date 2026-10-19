import { Globe, Mail, MessageCircle } from "lucide-react";
import type { Channel } from "./demo-inquiries";

const icons = { WhatsApp: MessageCircle, Email: Mail, "Website chat": Globe } as const;

export function ChannelIcon({ channel, size = 14 }: { channel: Channel; size?: number }) {
  const Icon = icons[channel];
  return <Icon size={size} aria-hidden />;
}
