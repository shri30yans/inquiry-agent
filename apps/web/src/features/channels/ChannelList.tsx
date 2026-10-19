import { Globe, Mail, MessageCircle, Code, Paintbrush, SlidersHorizontal } from "lucide-react";
import { Link } from "react-router";
import { useAccountPath } from "@/features/session/workspace";
import { Badge } from "@/shared/ui/badge";
import { Button } from "@/shared/ui/button";
import type { Channel } from "@/shared/api/channelTypes";
import { accountStatusLabel, canSync, channelTitle, directionStatusLabel } from "./status";
import { SyncButton } from "./SyncButton";

interface ChannelListProps {
  channels: Channel[];
  canEdit: boolean;
  onEdit: (id: string) => void;
}

export function ChannelList({ channels, canEdit, onEdit }: ChannelListProps) {
  return (
    <ul className="divide-y divide-border">
      {channels.map((channel) => (
        <ChannelRow key={channel.id} channel={channel} canEdit={canEdit} onEdit={onEdit} />
      ))}
    </ul>
  );
}

interface ChannelRowProps {
  channel: Channel;
  canEdit: boolean;
  onEdit: (id: string) => void;
}

function ChannelRow({ channel, canEdit, onEdit }: ChannelRowProps) {
  const path = useAccountPath();
  const title = channelTitle(channel);
  const isEmail = channel.channel === "email";
  const isWebsite = channel.channel === "website";
  const Icon = isEmail ? Mail : isWebsite ? Globe : MessageCircle;
  return (
    <li className="grid grid-cols-[auto_minmax(0,1fr)_auto_auto] items-center gap-3 px-5 py-4 max-[760px]:grid-cols-[auto_minmax(0,1fr)] max-sm:px-4">
      <span className="grid size-9 place-items-center rounded-md bg-muted text-muted-foreground">
        <Icon size={18} aria-hidden />
      </span>
      <div className="grid min-w-0">
        <strong className="truncate">{title}</strong>
        <span className="truncate text-sm text-muted-foreground">
          {isEmail ? "Email" : isWebsite ? "Website API" : "WhatsApp Cloud API"}
          {!isWebsite && title !== channel.address ? ` · ${channel.address}` : ""}
        </span>
      </div>
      <div className="flex flex-wrap items-center gap-2 max-[760px]:col-start-2 max-[760px]:row-start-2">
        {isEmail ? <EmailHealth channel={channel} /> : isWebsite && channel.status === "active" ? <Badge>Available</Badge> : <AccountHealth channel={channel} />}
      </div>
      <div className="flex flex-wrap items-center justify-end gap-2 max-[760px]:col-start-2 max-[760px]:row-start-3 max-[760px]:justify-start">
        {canSync(channel) ? <SyncButton channel={channel} /> : null}
        <Button asChild size="sm" variant="ghost">
          <Link to={path("channels", channel.id, "handling")}><SlidersHorizontal size={14} aria-hidden />Handling</Link>
        </Button>
        {isWebsite ? <Button asChild size="sm" variant="ghost"><Link to={path("channels",channel.id,"install")}><Code size={14} aria-hidden />Install</Link></Button> : null}
        {canEdit && isWebsite ? (
          <Button asChild size="sm" variant="ghost">
            <Link to={path("channels", channel.id, "widget")}><Paintbrush size={14} aria-hidden />Widget</Link>
          </Button>
        ) : null}
        {canEdit ? (
          <Button size="sm" variant="ghost" onClick={() => { onEdit(channel.id); }} aria-label={`Manage ${title}`}>
            Manage
          </Button>
        ) : null}
      </div>
    </li>
  );
}

function EmailHealth({ channel }: { channel: Channel }) {
  const inbox = directionStatusLabel(channel.inbox_status);
  const outbox = directionStatusLabel(channel.outbox_status);
  return (
    <>
      <Badge variant={inbox.tone}>Inbox: {inbox.label}</Badge>
      <Badge variant={outbox.tone}>Outbox: {outbox.label}</Badge>
    </>
  );
}

function AccountHealth({ channel }: { channel: Channel }) {
  const status = accountStatusLabel(channel.status);
  return <Badge variant={status.tone}>{status.label}</Badge>;
}
