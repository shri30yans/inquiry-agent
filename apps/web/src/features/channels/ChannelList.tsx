import { Globe, Mail, MessageCircle } from "lucide-react";
import { Badge } from "@/shared/ui/Badge";
import { Button } from "@/shared/ui/Button";
import type { Channel } from "./api";
import { accountStatusLabel, canSync, channelTitle, directionStatusLabel } from "./status";
import { SyncButton } from "./SyncButton";
import styles from "./ChannelList.module.css";

interface ChannelListProps {
  channels: Channel[];
  canEdit: boolean;
  onEdit: (id: string) => void;
}

export function ChannelList({ channels, canEdit, onEdit }: ChannelListProps) {
  return (
    <ul className={styles.list}>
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
  const title = channelTitle(channel);
  const isEmail = channel.channel === "email";
  const isWebsite = channel.channel === "website";
  const Icon = isEmail ? Mail : isWebsite ? Globe : MessageCircle;
  return (
    <li className={styles.row}>
      <span className={styles.icon}>
        <Icon size={18} aria-hidden />
      </span>
      <div className={styles.identity}>
        <strong className={styles.title}>{title}</strong>
        <span className={styles.meta}>
          {isEmail ? "Email" : isWebsite ? "Website API" : "WhatsApp Cloud API"}
          {!isWebsite && title !== channel.address ? ` · ${channel.address}` : ""}
        </span>
      </div>
      <div className={styles.health}>
        {isEmail ? <EmailHealth channel={channel} /> : isWebsite && channel.status === "active" ? <Badge tone="success">Available</Badge> : <AccountHealth channel={channel} />}
      </div>
      <div className={styles.actions}>
        {canSync(channel) ? <SyncButton channel={channel} /> : null}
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
      <Badge tone={inbox.tone}>Inbox: {inbox.label}</Badge>
      <Badge tone={outbox.tone}>Outbox: {outbox.label}</Badge>
    </>
  );
}

function AccountHealth({ channel }: { channel: Channel }) {
  const status = accountStatusLabel(channel.status);
  return <Badge tone={status.tone}>{status.label}</Badge>;
}
