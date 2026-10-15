import { Link } from "react-router";
import { Globe, Mail, MessageCircle } from "lucide-react";
import { Badge } from "@/shared/ui/Badge";
import { relativeTime } from "@/shared/lib/format";
import type { ConversationSummary } from "../api";
import { channelLabels, statusLabels, statusTones } from "../labels";
import styles from "./ConversationRow.module.css";

interface ConversationRowProps {
  conversation: ConversationSummary;
  href: string;
  selected: boolean;
}

function conversationTitle(conversation: Pick<ConversationSummary, "contact_name" | "contact_address" | "subject">): string {
  return conversation.contact_name || conversation.contact_address || conversation.subject || "Unknown contact";
}

export function ConversationRow({ conversation, href, selected }: ConversationRowProps) {
  const unread = conversation.unread_count > 0;
  const ChannelIcon = conversation.channel === "email" ? Mail : conversation.channel === "website" ? Globe : MessageCircle;
  return (
    <Link to={href} className={styles.row} aria-current={selected ? "page" : undefined} data-unread={unread || undefined}>
      <span className={styles.top}>
        <span className={styles.name}>{conversationTitle(conversation)}</span>
        {conversation.last_message_at ? (
          <time className={styles.time} dateTime={conversation.last_message_at}>
            {relativeTime(conversation.last_message_at)}
          </time>
        ) : null}
      </span>
      {conversation.channel === "email" && conversation.subject ? <span className={styles.subject}>{conversation.subject}</span> : null}
      <span className={styles.preview}>{conversation.preview || "No message text"}</span>
      <span className={styles.meta}>
        <span className={styles.channel}>
          <ChannelIcon size={13} aria-hidden />
          {channelLabels[conversation.channel]}
        </span>
        <Badge tone={statusTones[conversation.status]}>{statusLabels[conversation.status]}</Badge>
        {conversation.assignee_name ? <span className={styles.assignee}>{conversation.assignee_name}</span> : null}
        {unread ? <span className={styles.unread}>{conversation.unread_count} new</span> : null}
      </span>
    </Link>
  );
}
