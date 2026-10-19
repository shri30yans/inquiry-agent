import { useAccountPath } from "@/features/session/workspace";
import { Link } from "react-router";
import type { Channel } from "@/shared/api/channelTypes";

export function ChannelNavigation({ channel }: { channel: Channel }) {
  const path = useAccountPath();
  return (
    <nav aria-label={`${channel.name} settings`} className="flex gap-1 overflow-x-auto border-b border-border">
      {[
        { label: "Connection", to: `${path("channels")}?channel=${encodeURIComponent(channel.id)}` },
        { label: "Handling", to: path("channels", channel.id, "handling") },
        ...(channel.channel === "website" ? [{ label: "Widget appearance", to: path("channels", channel.id, "widget") }, { label: "Install", to: path("channels", channel.id, "install") }] : []),
      ].map((item) => <Link key={item.label} to={item.to} className="whitespace-nowrap border-b-2 border-transparent px-3 py-2 text-sm text-muted-foreground hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring">{item.label}</Link>)}
    </nav>
  );
}
