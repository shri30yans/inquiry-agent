import { Link } from "react-router";
import { ArrowLeft, Globe, Mail, MessageCircle, PanelRight, RefreshCw } from "lucide-react";
import { Badge } from "@/shared/ui/Badge";
import { Button, IconButton } from "@/shared/ui/Button";
import motion from "@/shared/styles/motion.module.css";
import type { ConversationDetail } from "../api";
import { channelLabels, statusLabels, statusTones } from "../labels";
import { StatusSelect } from "./StatusSelect";
import styles from "./ThreadHeader.module.css";

interface ThreadHeaderProps {
  conversation: ConversationDetail;
  title: string;
  backHref: string;
  detailsId: string;
  detailsOpen: boolean;
  onToggleDetails: () => void;
  refreshing: boolean;
  onRefresh: () => void;
}

export function ThreadHeader({ conversation, title, backHref, detailsId, detailsOpen, onToggleDetails, refreshing, onRefresh }: ThreadHeaderProps) {
  const ChannelIcon = conversation.channel === "email" ? Mail : conversation.channel === "website" ? Globe : MessageCircle;
  return (
    <header className={styles.header}>
      <Link to={backHref} className={styles.back}>
        <ArrowLeft size={16} aria-hidden />
        All conversations
      </Link>
      <div className={styles.summary}>
        <h2 className={styles.title}>{title}</h2>
        <p className={styles.facts}>
          <span className={styles.channel}>
            <ChannelIcon size={14} aria-hidden />
            {channelLabels[conversation.channel]}
          </span>
          <Badge tone={statusTones[conversation.status]}>{statusLabels[conversation.status]}</Badge>
          {conversation.human_takeover ? <Badge>AI drafts paused</Badge> : null}
          {conversation.channel === "email" && conversation.subject && conversation.subject !== title ? (
            <span className={styles.subject}>{conversation.subject}</span>
          ) : null}
        </p>
      </div>
      <div className={styles.controls}>
        <StatusSelect conversation={conversation} />
        <IconButton label="Refresh conversation" onClick={onRefresh} disabled={refreshing}>
          <RefreshCw size={16} aria-hidden className={refreshing ? motion.spin : undefined} />
        </IconButton>
        <Button
          size="sm"
          className={styles.detailsToggle}
          icon={<PanelRight size={15} aria-hidden />}
          aria-expanded={detailsOpen}
          aria-controls={detailsId}
          onClick={onToggleDetails}
        >
          Details
        </Button>
      </div>
    </header>
  );
}
